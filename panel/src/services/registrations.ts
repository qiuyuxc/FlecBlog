import type { Env, PageQuery, PageResult } from '../types/common'
import type {
  PatchRegistrationRequest,
  Registration,
  RegistrationFilter,
  RegistrationResponse,
  RegisterRequest,
} from '../types/registrations'
import { ApiError, paginate, siteDisplaySql } from '../utils'

/** 自建面板只接受使用本实例共享密钥的站点注册。 */
async function authorizeRegistration(env: Env, apiKey?: string) {
  if (!env.PANEL_API_KEY) throw new ApiError(503, '请先配置 PANEL_API_KEY')
  if (!apiKey || typeof apiKey !== 'string') throw new ApiError(403, '未授权的站点')
  const encoder = new TextEncoder()
  const digest = (value: string) => crypto.subtle.digest('SHA-256', encoder.encode(value))
  const [actual, expected] = await Promise.all([digest(apiKey), digest(env.PANEL_API_KEY)])
  if (!crypto.subtle.timingSafeEqual(actual, expected)) throw new ApiError(403, '未授权的站点')
}

/** 转换为输出结构 */
function toRegistrationResponse(row: Registration): RegistrationResponse {
  const { is_official, ...rest } = row
  return { ...rest, version: is_official === 0 ? '未授权' : rest.version || '—' }
}

/** 按 client_key 查询 */
export async function findByClientKey(env: Env, clientKey: string): Promise<Registration | null> {
  return env.DB.prepare('SELECT * FROM registrations WHERE client_key = ?')
    .bind(clientKey)
    .first<Registration>()
}

/** 按 ID 查询 */
export async function findById(env: Env, id: string): Promise<RegistrationResponse | null> {
  const row = await env.DB.prepare(
    `SELECT id, client_key, ${siteDisplaySql()} AS site_url, api_url, version,
            first_seen_at, last_seen_at, banned, remark, is_official
     FROM registrations WHERE id = ?`
  )
    .bind(id)
    .first<Registration>()
  return row ? toRegistrationResponse(row) : null
}

/** 部署列表，支持按版本、首次上线、最后活跃排序 */
export async function listRegistrations(
  env: Env,
  query: PageQuery,
  filter: RegistrationFilter = {}
): Promise<PageResult<RegistrationResponse>> {
  const sortable = new Set(['first_seen_at', 'last_seen_at'])
  const sortBy = query.sortBy && sortable.has(query.sortBy) ? query.sortBy : 'last_seen_at'
  const sortOrder = query.sortOrder === 'asc' ? 'ASC' : 'DESC'

  const conditions: string[] = []
  const binds: string[] = []
  if (filter.version) {
    conditions.push('version = ?')
    binds.push(filter.version)
    conditions.push('is_official = 1')
  }
  if (filter.banned === '0' || filter.banned === '1') {
    conditions.push('banned = ?')
    binds.push(filter.banned)
  }
  const siteSql = siteDisplaySql()
  if (filter.site) {
    conditions.push(`${siteSql} LIKE ?`)
    binds.push(`%${filter.site}%`)
  }
  const where = conditions.length ? `WHERE ${conditions.join(' AND ')}` : ''

  const result = await paginate<Registration>(
    env,
    `SELECT id, client_key, ${siteSql} AS site_url, api_url, version,
            first_seen_at, last_seen_at, banned, remark, is_official
     FROM registrations ${where} ORDER BY ${sortBy} ${sortOrder} LIMIT ? OFFSET ?`,
    `SELECT COUNT(*) AS total FROM registrations ${where}`,
    query,
    binds
  )
  return { ...result, items: result.items.map(toRegistrationResponse) }
}

/** 注册或心跳 */
export async function registerOrHeartbeat(env: Env, input: RegisterRequest, siteUrl?: string) {
  const { client_key, api_key, api_url, version } = input
  await authorizeRegistration(env, api_key)

  // 已注册部署的心跳
  if (client_key) {
    const existing = await findByClientKey(env, client_key)
    if (!existing) throw new ApiError(401, 'client_key not found')
    if (existing.banned === 1) throw new ApiError(403, '站点已禁用')
    await buildActivityUpdate(env, existing, siteUrl, version, 1, api_url).run()
    return { status: 'ok' }
  }

  // 首次注册
  const clientKey = `panel_${crypto.randomUUID().replace(/-/g, '').slice(0, 24)}`
  await env.DB.prepare(
    'INSERT INTO registrations (client_key, site_url, api_url, version, is_official) VALUES (?, ?, ?, ?, 1)'
  ).bind(clientKey, siteUrl || '', api_url || '', version || '').run()

  return { client_key: clientKey }
}

/** 构造活跃信息更新语句 */
export function buildActivityUpdate(
  env: Env,
  reg: Registration,
  siteUrl?: string,
  version?: string,
  isOfficial?: 0 | 1,
  apiUrl?: string
): D1PreparedStatement {
  const nextUrl = siteUrl && siteUrl !== reg.site_url ? siteUrl : reg.site_url
  const nextApiUrl = apiUrl && apiUrl !== reg.api_url ? apiUrl : reg.api_url

  return env.DB.prepare(
    "UPDATE registrations SET last_seen_at = datetime('now'), site_url = ?, version = ?, is_official = COALESCE(?, is_official), api_url = ? WHERE id = ?"
  ).bind(nextUrl, version ?? reg.version, isOfficial ?? null, nextApiUrl, reg.id)
}

/** 编辑封禁与备注 */
export async function updateRegistration(
  env: Env,
  id: string,
  patch: PatchRegistrationRequest
): Promise<void> {
  if (patch.banned === undefined && patch.remark === undefined) {
    throw new ApiError(400, 'No fields to update')
  }

  await env.DB.prepare(
    'UPDATE registrations SET banned = COALESCE(?, banned), remark = COALESCE(?, remark) WHERE id = ?'
  )
    .bind(patch.banned ?? null, patch.remark ?? null, id)
    .run()
}
