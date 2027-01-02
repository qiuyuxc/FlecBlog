'use strict';

// 协议库在首次加载时选择平台，部分接口在发起请求时还会再次读取此值。
process.env.platform = 'lite';

const { randomBytes, randomUUID } = require('node:crypto');
const QRCode = require('qrcode');
const { appid, clientver, isLite, calculateMid, createRequest } = require('kugoumusicapi/util');
const qrKey = require('kugoumusicapi/module/login_qr_key');
const qrCheck = require('kugoumusicapi/module/login_qr_check');
const register = require('kugoumusicapi/module/register_dev');
const detail = require('kugoumusicapi/module/user_detail');
const membership = require('kugoumusicapi/module/user_vip_detail');
const playlistTracks = require('kugoumusicapi/module/playlist_track_all');
const search = require('kugoumusicapi/module/search');
const audio = require('kugoumusicapi/module/audio');
const images = require('kugoumusicapi/module/images');
const albumSongs = require('kugoumusicapi/module/album_songs');
const artistSongs = require('kugoumusicapi/module/artist_audios');
const findLyric = require('kugoumusicapi/module/search_lyric');
const downloadLyric = require('kugoumusicapi/module/lyric');
const songURL = require('kugoumusicapi/module/song_url');
const { GatewayError, isObject, isID, isKey, isKeyword, route } = require('./routes');

if (!isLite || appid !== 3116) throw new Error('KuGou Concept is required');

function newDevice() {
  const guid = randomUUID().replaceAll('-', '');
  return {
    KUGOU_API_GUID: guid,
    KUGOU_API_MID: calculateMid(guid),
    KUGOU_API_DEV: randomBytes(5).toString('hex').toUpperCase(),
  };
}

function hasDevice(cookie) {
  return isObject(cookie) && isKey(cookie.KUGOU_API_MID) && isKey(cookie.KUGOU_API_GUID) && isKey(cookie.KUGOU_API_DEV);
}

function pending(cookie) {
  return hasDevice(cookie) && Object.keys(cookie).length === 3;
}

function authorized(cookie) {
  return hasDevice(cookie) && Object.keys(cookie).length === 6 && isID(cookie.userid) && isKey(cookie.dfid) &&
    typeof cookie.token === 'string' && cookie.token.length > 0 && cookie.token.length <= 4096;
}

function identity(data) {
  return { userid: data.userid ?? data.userId, user_id: data.user_id };
}

function isHash(value) {
  return typeof value === 'string' && /^[a-f\d]{32}$/i.test(value);
}

function trackCover(track) {
  return track.Image || track.AlbumImage || track.cover || track.sizable_cover ||
    track.album_info?.cover || track.trans_param?.union_cover;
}

function kugouRoutes(request = createRequest) {
  const publicDevice = newDevice();

  async function call(operation, input) {
    const result = await operation(input, options => {
      // 图片模块已把应用参数写入 URL。
      if (operation === images) return request(options);
      // 二维码模块会覆盖默认 appid，播放模块会覆盖 clientver。统一在协议库发送前修正。
      const params = { ...options.params, appid, clientver };
      if (operation === songURL) params.version = clientver;
      return request({ ...options, params });
    }).catch(error => error);
    if (result?.headers?.['ssa-code']) throw new GatewayError(429);
    const body = result?.body;
    const status = Number(body?.status ?? 0);
    const errorCode = Number(body?.error_code ?? 0);
    const errcode = Number(body?.errcode ?? 0);
    if (![status, errorCode, errcode].every(Number.isSafeInteger)) throw new GatewayError(502);
    // 歌词搜索的正常结果同时包含 status=200 和 errcode=200。
    const expected = operation === findLyric || operation === downloadLyric ? 200 : 1;
    const ok = errcode === 0 || (operation === findLyric && errcode === 200);
    if (status !== expected || errorCode || !ok) {
      throw new GatewayError(502, { status, error_code: errorCode || errcode });
    }
    return body;
  }

  return {
    '/kugou/login/qr/key': route({}, async (_, response) => {
      const cookie = newDevice();
      const { data } = await call(qrKey, { cookie });
      if (!isKey(data?.qrcode)) throw new GatewayError(502);
      const device = { KUGOU_API_PLATFORM: 'lite', ...cookie };
      response.setHeader('Set-Cookie', Object.entries(device).map(([key, value]) => `${key}=${value}; Path=/kugou; HttpOnly`));
      return { status: 1, data: { qrcode: data.qrcode } };
    }),

    '/kugou/login/qr/create': route({ key: isKey, qrimg: value => value === true }, async ({ key }) => {
      const link = new URL('https://h5.kugou.com/apps/loginQRCode/html/index.html');
      link.searchParams.set('appid', String(appid));
      link.searchParams.set('qrcode', key);
      const url = link.toString();
      return { code: 200, data: { url, base64: await QRCode.toDataURL(url) } };
    }),

    '/kugou/login/qr/check': route({ key: isKey, cookie: pending }, async params => {
      const { data } = await call(qrCheck, params);
      const { status, userid, token, dfid } = data;
      if (Number(status) !== 4) return { status: 1, data: { status } };
      return { status: 1, data: { status, userid, token, dfid } };
    }),

    '/kugou/register/dev': route({ cookie: pending }, async params => {
      const { data } = await call(register, params);
      return { status: 1, data: { dfid: data.dfid } };
    }),

    '/kugou/user/detail': route({ cookie: authorized }, async params => {
      const { data } = await call(detail, params);
      // 部分概念版账号只返回昵称。授权主体由 Flec 根据扫码结果核对。
      const user = data ?? {};
      return { status: 1, data: { ...identity(user), nickname: user.nickname ?? user.nick_name } };
    }),

    '/kugou/user/vip/detail': route({ cookie: authorized }, async params => {
      const { data } = await call(membership, params);
      if (!isObject(data)) throw new GatewayError(502);
      const plans = data.busi_vip?.map(({ busi_type, product_type, is_vip }) => ({ busi_type, product_type, is_vip }));
      return { status: 1, data: { ...identity(data), is_vip: data.is_vip, vip_type: data.vip_type, busi_vip: plans } };
    }),

    '/kugou/playlist/track/all': route({
      id: value => typeof value === 'string' && /^collection_(?:\d{1,19}_){3}\d{1,19}$/.test(value),
      page: value => Number.isSafeInteger(value) && value > 0,
      pagesize: value => Number.isSafeInteger(value) && value > 0 && value <= 300,
    }, async ({ id, page, pagesize }) => {
      if ((page - 1) * pagesize >= 10000) throw new GatewayError(400);
      // 始终匿名读取公开歌单，避免站长登录后将私密曲目带入站内列表。
      const { data } = await call(playlistTracks, { id, page, pagesize, cookie: publicDevice });
      if (!Array.isArray(data?.songs)) throw new GatewayError(502);
      const { is_pri, global_collection_id } = data.list_info ?? {};
      if (Number(is_pri ?? 0) !== 0 || (global_collection_id && global_collection_id !== id)) {
        throw new GatewayError(404, { status: 2 });
      }
      // 保留屏蔽行的占位，接收端按上游行数翻页。
      const songs = data.songs.map(song => {
        if (!song?.hash || Number(song.shield) > 0) return {};
        return {
          name: song.name, hash: song.hash, cover: trackCover(song),
          singerinfo: song.singerinfo?.map(singer => ({ name: singer.name })),
        };
      });
      return { status: 1, data: { count: data.count, begin_idx: data.begin_idx, songs } };
    }),

    '/kugou/audio': route({ hash: isHash }, async ({ hash }) => {
      const { data } = await call(audio, { hash, cookie: publicDevice });
      const song = data?.find(item => item.hash?.toLowerCase() === hash.toLowerCase());
      if (!song || Number(song.is_publish) === 0) return { status: 1, data: [] };
      let cover = trackCover(song);
      if (!cover) {
        // 单曲详情通常只有曲名。封面服务暂时不可用时仍可选曲和播放。
        const pictures = await call(images, { hash, count: 1, cookie: publicDevice }).catch(() => null);
        cover = pictures?.data?.[0]?.album?.[0]?.sizable_cover;
      }
      return { status: 1, data: [{ hash: song.hash, audio_name: song.audio_name, trans_param: { union_cover: cover } }] };
    }),

    '/kugou/album/songs': route({
      id: isID, page: value => Number.isInteger(value) && value > 0 && value <= 334,
      pagesize: value => value === 30,
    }, async params => {
      const { data } = await call(albumSongs, { ...params, cookie: publicDevice });
      if (!Array.isArray(data?.songs)) throw new GatewayError(502);
      const songs = data.songs.slice(0, 30).map(song => {
        const { audio_info, base } = song;
        if (!audio_info?.hash || Number(base?.is_publish) === 0) return {};
        return {
          audio_info: { hash: audio_info.hash },
          base: { audio_name: base?.audio_name, author_name: base?.author_name },
          album_info: { cover: trackCover(song) },
        };
      });
      return { status: 1, data: { total: data.total, songs } };
    }),

    '/kugou/artist/audios': route({
      id: isID, sort: value => value === 'hot', pagesize: value => value === 30,
    }, async params => {
      const { data } = await call(artistSongs, { ...params, cookie: publicDevice });
      if (!Array.isArray(data)) throw new GatewayError(502);
      const songs = data.slice(0, 30).map(song => ({
        hash: song.hash, audio_name: song.audio_name, author_name: song.author_name,
        trans_param: { union_cover: trackCover(song) },
      }));
      return { status: 1, data: songs };
    }),

    '/kugou/search': route({
      keywords: isKeyword, type: value => value === 'song', pagesize: value => value === 20,
    }, async params => {
      const { data } = await call(search, { ...params, cookie: publicDevice });
      if (!Array.isArray(data?.lists)) throw new GatewayError(502);
      const lists = data.lists.slice(0, 20).map(track => ({
        FileHash: track.FileHash, SongName: track.SongName, SingerName: track.SingerName,
        AlbumName: track.AlbumName, Image: trackCover(track), Duration: track.Duration,
      }));
      return { status: 1, data: { lists } };
    }),

    '/kugou/search/lyric': route({ hash: isHash }, async ({ hash }) => {
      const { candidates } = await call(findLyric, { hash, cookie: publicDevice });
      const match = candidates?.[0];
      if (!match) return { status: 200, candidates: [] };
      const id = String(match.id);
      if (!isID(id) || !isKey(match.accesskey)) throw new GatewayError(502);
      return { status: 200, candidates: [{ id, accesskey: match.accesskey }] };
    }),

    '/kugou/lyric': route({
      id: isID, accesskey: isKey, fmt: value => value === 'lrc', decode: value => value === true,
    }, async params => {
      const { decodeContent } = await call(downloadLyric, { ...params, cookie: publicDevice });
      if (typeof decodeContent !== 'string' || Buffer.byteLength(decodeContent) > 256 << 10) throw new GatewayError(502);
      return { status: 200, decodeContent };
    }),

    '/kugou/song/url': route({
      hash: isHash,
      quality: value => value === '128',
      cookie: authorized,
    }, async params => {
      const song = await call(songURL, params);
      return {
        status: 1, hash: song.hash, std_hash: song.std_hash, extName: song.extName ?? song.extname,
        url: Array.isArray(song.url) ? song.url.slice(0, 1) : [],
        priv_status: song.priv_status, is_free_part: song.is_free_part,
        fail_process: song.fail_process?.length ? [{}] : [],
      };
    }),
  };
}

module.exports = { kugouRoutes };
