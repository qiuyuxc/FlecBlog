'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const { randomUUID } = require('node:crypto');
const { once } = require('node:events');
const axios = require('axios');
const { createServer } = require('../src/server');
const { clientver } = require('kugoumusicapi/util');

async function start(t, options = {}) {
  const logs = [];
  const token = randomUUID();
  const server = createServer({ ...options, token, log: line => logs.push(line) });
  server.listen(0, '127.0.0.1');
  await once(server, 'listening');
  t.after(() => server.close());
  const base = `http://127.0.0.1:${server.address().port}`;
  const headers = { 'Content-Type': 'application/json', Authorization: `Bearer ${token}` };
  async function post(path, params = {}, status = 200) {
    const response = await fetch(base + path + '?timestamp=123', { method: 'POST', headers, body: JSON.stringify(params) });
    assert.equal(response.status, status, path);
    assert.match(response.headers.get('cache-control'), /no-store/);
    return { body: await response.json(), headers: response.headers };
  }
  return { base, headers, post, logs };
}

// 在协议库构造完最终请求之后拦截，防止库内部再次写入普通版参数。
function mockTransport(t, adapter) {
  const original = axios.defaults.adapter;
  axios.defaults.adapter = adapter;
  t.after(() => { axios.defaults.adapter = original; });
}

test('概念版生成二维码、扫码、用户详情、会员和播放都使用同一应用及设备', async t => {
  const key = randomUUID();
  const token = randomUUID();
  const hash = '1'.repeat(32);
  const requests = [];
  let state = 1;
  mockTransport(t, async config => {
    const { params, url } = config;
    requests.push({
      url, appid: params.appid, clientver: params.clientver, version: params.version,
      mid: params.mid, authorized: params.token === token && params.userid === '123',
      concept: params.busi_type === 'concept', qr: params.qrcode_txt, quality: params.quality,
    });
    let data;
    switch (url) {
      case '/v2/qrcode': data = { qrcode: key }; break;
      case '/v2/get_userinfo_qrcode': data = { status: state, userid: 123, token, dfid: randomUUID() }; break;
      case '/v3/get_my_info': data = { nickname: 'Owner', private: token }; break;
      case '/v1/get_union_vip':
        data = { user_id: '123', is_vip: 0, busi_vip: [{ busi_type: 'concept', product_type: 'svip', is_vip: 1 }] };
        break;
      case '/v5/url':
        return { status: 200, headers: {}, data: { status: 1, hash, url: ['https://webfs.kugou.com/music.mp3'], priv_status: 0, token } };
      default: throw new Error('意外接口');
    }
    return { status: 200, headers: {}, data: { status: '1', error_code: '0', data } };
  });
  const { post, logs } = await start(t);
  const qr = await post('/kugou/login/qr/key');
  assert(qr.body.data.qrcode === key);
  const cookie = Object.fromEntries(qr.headers.getSetCookie().map(line => line.split(';')[0].split('=')));
  assert.equal(cookie.KUGOU_API_PLATFORM, 'lite');
  delete cookie.KUGOU_API_PLATFORM;
  const { body } = await post('/kugou/login/qr/create', { key, qrimg: true });
  const link = new URL(body.data.url);
  assert.equal(link.searchParams.get('appid'), '3116');
  assert(link.searchParams.get('qrcode') === key);
  assert(body.data.base64.startsWith('data:image/png;base64,iVBOR'));
  const waiting = await post('/kugou/login/qr/check', { key, cookie });
  assert.deepEqual(waiting.body.data, { status: 1 });
  state = 4;
  const connected = await post('/kugou/login/qr/check', { key, cookie });
  assert(connected.body.data.token === token);
  Object.assign(cookie, { userid: '123', token, dfid: connected.body.data.dfid });
  const user = await post('/kugou/user/detail', { cookie });
  assert.deepEqual(user.body.data, { nickname: 'Owner' });
  const vip = await post('/kugou/user/vip/detail', { cookie });
  assert.equal(vip.body.data.busi_vip[0].is_vip, 1);
  const audio = await post('/kugou/song/url', { hash, quality: '128', cookie });
  assert.equal(audio.body.priv_status, 0);
  assert(!('token' in audio.body));
  assert.equal(requests.length, 6);
  assert(requests.every(req => req.appid === 3116 && req.clientver === clientver && req.mid === cookie.KUGOU_API_MID));
  assert.equal(new URL(requests[0].qr).searchParams.get('appid'), '3116');
  assert(requests.slice(3).every(req => req.authorized));
  assert(requests[4].concept);
  assert.equal(requests[5].version, clientver);
  assert.equal(requests[5].quality, '128');
  assert(logs.every(line => !line.includes(token) && !line.includes(key) && !line.includes(cookie.KUGOU_API_MID)));
});

test('酷狗公开自建歌单按页匿名读取，仅返回曲目字段并保留屏蔽行位置', async t => {
  const id = 'collection_3_123_7_0';
  const hash = 'a'.repeat(32);
  const calls = [];
  let info = { global_collection_id: id, is_pri: 0 };
  const { post, logs } = await start(t, {
    kugouRequest: async options => {
      calls.push(options);
      const songs = [
        { hash, name: 'Artist - Track', singerinfo: [{ name: 'Artist', id: 3 }], trans_param: { union_cover: 'cover' } },
        { fileid: 7, shield: 1 },
      ];
      const data = { list_info: info, count: 4, begin_idx: 2, songs, creator: 'Creator' };
      return { body: { status: 1, data } };
    },
  });
  const route = '/kugou/playlist/track/all';
  const params = { id, page: 2, pagesize: 2 };
  const { body } = await post(route, params);
  assert.deepEqual(body.data, {
    count: 4, begin_idx: 2,
    songs: [{ hash, name: 'Artist - Track', singerinfo: [{ name: 'Artist' }], cover: 'cover' }, {}],
  });
  assert.equal(calls[0].params.global_collection_id, id);
  assert.equal(calls[0].params.begin_idx, 2);
  assert.equal(calls[0].params.appid, 3116);
  assert(!calls[0].cookie.userid && !calls[0].cookie.token);
  for (const extra of [{ id: 'collection_3_1' }, { page: 0 }, { pagesize: 301 }, { page: 5001 }, { cookie: {} }]) {
    await post(route, { ...params, ...extra }, 400);
  }
  assert.equal(calls.length, 1);
  info = { ...info, is_pri: '1' };
  await post(route, params, 404);
  info = { global_collection_id: 'collection_3_456_8_0', is_pri: 0 };
  await post(route, params, 404);
  assert(logs.every(line => !line.includes(id) && !line.includes(hash)));
});

test('酷狗自建歌单按原曲标识匿名查询 LRC 歌词', async t => {
  const hash = 'b'.repeat(32);
  const accesskey = 'test-lyric-key';
  const text = '[00:01.00]Lyric';
  const calls = [];
  const { post, logs } = await start(t, {
    kugouRequest: async options => {
      calls.push(options);
      if (options.url === '/v1/search') {
        return { body: { status: 200, errcode: 200, candidates: [{ id: '456', accesskey, extra: 1 }] } };
      }
      return { body: { status: 200, content: Buffer.from(text).toString('base64') } };
    },
  });
  const search = await post('/kugou/search/lyric', { hash });
  assert.deepEqual(search.body.candidates, [{ id: '456', accesskey }]);
  const params = { ...search.body.candidates[0], fmt: 'lrc', decode: true };
  const lyrics = await post('/kugou/lyric', params);
  assert.deepEqual(lyrics.body, { status: 200, decodeContent: text });
  await post('/kugou/lyric', { ...params, cookie: {} }, 400);
  assert.equal(calls.length, 2);
  assert.equal(calls[0].params.hash, hash);
  assert.equal(calls[1].params.accesskey, accesskey);
  assert(calls.every(call => !call.cookie.token && !call.cookie.userid));
  assert(logs.every(line => !line.includes(accesskey) && !line.includes(hash)));
});

test('网易云只在确认后返回凭据，歌单与歌词匿名，音源走标准档并保留试听和限流状态', async t => {
  const key = randomUUID();
  const cookie = `MUSIC_U=${randomUUID()}`;
  let state = 801;
  const requests = [];
  const { post, logs } = await start(t, {
    neteaseRequest: async (path, data, options) => {
      requests.push({ path, data, authorized: options.cookie === cookie, anonymous: !options.cookie });
      const ok = body => ({ status: 200, body: { code: 200, ...body } });
      switch (path) {
        case '/api/login/qrcode/unikey': return ok({ unikey: key });
        case '/api/login/qrcode/client/login': return { body: { code: state }, cookie: [`${cookie}; HttpOnly`] };
        case '/api/w/nuser/account/get': return ok({ profile: { userId: 3, nickname: 'N', vipType: 11, private: cookie } });
        case '/api/v6/playlist/detail': return ok({ playlist: { trackIds: [{ id: 1 }, { id: 2 }] } });
        case '/api/v3/song/detail': return ok({ songs: JSON.parse(data.c) });
        case '/api/song/lyric': return ok({ lrc: { lyric: 'hello' } });
        case '/api/song/enhance/player/url':
          if (data.ids === '["3"]') throw { body: { code: -460, msg: cookie } };
          return ok({ data: [{ id: 2, url: 'https://m7.music.126.net/example', code: 200, freeTrialInfo: { end: 30 } }] });
        case '/api/logout': return ok({});
        default: throw new Error('意外接口');
      }
    },
  });
  await post('/netease/login/qr/key');
  const qr = await post('/netease/login/qr/create', { key, qrimg: 'true' });
  assert(new URL(qr.body.data.qrurl).searchParams.get('codekey') === key);
  assert.deepEqual((await post('/netease/login/qr/check', { key })).body, { code: 801 });
  state = 803;
  assert((await post('/netease/login/qr/check', { key })).body.cookie === cookie);
  const profile = await post('/netease/login/status', { cookie });
  assert.deepEqual(profile.body.data.profile, { userId: 3, nickname: 'N', vipType: 11 });
  const playlist = await post('/netease/playlist/track/all', { id: '3778678', offset: '1', limit: '501' });
  assert.equal(playlist.body.songs[0].id, 2);
  await post('/netease/lyric', { id: '2' });
  assert(requests.slice(4).every(req => req.anonymous));
  const track = await post('/netease/song/url', { id: '2', br: '128000', cookie });
  assert(track.body.data[0].freeTrialInfo);
  assert(requests.at(-1).authorized);
  assert.equal(requests.at(-1).data.br, 128000);
  const limited = await post('/netease/song/url', { id: '3', br: '128000' }, 429);
  assert.deepEqual(limited.body, { code: -460 });
  await post('/netease/logout', { cookie });
  assert(requests.at(-1).authorized);
  assert(logs.every(line => !line.includes(cookie) && !line.includes(key)));
});

test('电台只允许匿名单曲搜索，限制关键词、条数和响应字段', async t => {
  const keywords = '一首歌';
  const hash = 'f'.repeat(32);
  const song = { id: 123, name: 'Title', ar: [{ name: 'Artist' }], al: { name: 'Album', picUrl: 'cover' }, dt: 180000 };
  const track = { FileHash: hash, SongName: 'Title', SingerName: 'Artist', AlbumName: 'Album', Image: 'cover', Duration: 180 };
  let calls = 0;
  const { post, logs } = await start(t, {
    neteaseRequest: async (path, data, options) => {
      calls++;
      assert.equal(path, '/api/cloudsearch/pc');
      assert.equal(data.s, keywords);
      assert.equal(data.type, '1');
      assert.equal(data.limit, '20');
      assert(!options.cookie);
      const rows = Array(22).fill({ ...song, url: 'private', ar: [{ name: 'Artist', id: 42 }] });
      return { body: { code: 200, result: { songs: rows, extra: 'private' } } };
    },
    kugouRequest: async ({ url, params, cookie }) => {
      calls++;
      assert.equal(url, '/v2/search/song');
      assert.equal(params.keyword, keywords);
      assert.equal(params.pagesize, 20);
      assert.equal(params.appid, 3116);
      assert(!cookie.token && !cookie.userid);
      const lists = Array(22).fill({ ...track, url: 'private', OwnerID: 42 });
      return { body: { status: 1, data: { lists, extra: 'private' } } };
    },
  });
  const netease = { keywords, type: '1', limit: '20' };
  const kugou = { keywords, type: 'song', pagesize: 20 };
  assert.deepEqual((await post('/netease/cloudsearch', netease)).body.result, { songs: Array(20).fill(song) });
  assert.deepEqual((await post('/kugou/search', kugou)).body.data, { lists: Array(20).fill(track) });
  for (const extra of [{ keywords: ' ' }, { keywords: '歌'.repeat(65) }, { keywords: 'a\nb' }, { type: 'album' }, { cookie: {} }]) {
    await post('/netease/cloudsearch', { ...netease, ...extra }, 400);
    await post('/kugou/search', { ...kugou, ...extra }, 400);
  }
  assert.equal(calls, 2);
  assert(logs.every(line => !line.includes(keywords) && !line.includes(hash)));
});

test('动态按固定标识匿名读取单曲、专辑与歌手曲目，过滤无关字段和未发布曲目', async t => {
  const hash = 'a'.repeat(32);
  const cover = 'http://imge.kugou.com/stdmusic/{size}/album.jpg';
  const song = { id: 42, name: 'Title', ar: [{ name: 'Artist' }], al: { name: 'Album', picUrl: 'picture' } };
  let lookups = 0;
  let directCover;
  const { post } = await start(t, {
    neteaseRequest: async (uri, data, options) => {
      assert(!options.cookie);
      const tracks = [{ ...song, al: { name: 'Album' }, url: 'private' }];
      if (uri === '/api/v3/song/detail') assert.deepEqual(JSON.parse(data.c), [{ id: 42 }]);
      else assert(['/api/v1/artist/42', '/api/v1/album/42'].includes(uri));
      const field = uri.includes('/artist/') ? 'hotSongs' : 'songs';
      if (uri.includes('/album/')) return { body: { code: 200, songs: tracks, album: song.al } };
      tracks[0].album = song.al;
      return { body: { code: 200, [field]: tracks } };
    },
    kugouRequest: async ({ url, cookie, data, params }) => {
      assert(!cookie.token && !cookie.userid);
      const track = { hash, audio_name: 'Title', author_name: 'Artist', url: 'private' };
      if (url === '/v1/audio/audio') {
        assert.equal(data.data[0].hash, hash);
        return { body: { status: 1, data: [{ ...track, hash: 'b'.repeat(32) }, { ...track, cover: directCover }] } };
      }
      if (url.startsWith('/container/v2/image?')) {
        lookups++;
        const query = new URL(url, 'https://example.org').searchParams;
        assert.equal(JSON.parse(query.get('data'))[0].hash, hash);
        assert.equal(query.get('count'), '1');
        assert.equal(params.appid, undefined);
        if (lookups > 1) throw new Error('封面服务暂时不可用');
        return { body: { status: 1, data: [{ album: [{ sizable_cover: cover, private: true }] }] } };
      }
      if (url === '/v1/album_audio/lite') {
        assert.equal(data.pagesize, 30);
        const entry = { audio_info: { hash, private: true }, base: track, album_info: { cover: 'cover' } };
        return { body: { status: 1, data: { total: 2, songs: [entry, { ...entry, base: { is_publish: 0 } }] } } };
      }
      assert.equal(url, '/kmr/v1/audio_group/author');
      return { body: { status: 1, data: [track] } };
    },
  });
  assert.deepEqual((await post('/netease/song/detail', { ids: '42' })).body.songs, [song]);
  assert.deepEqual((await post('/netease/album', { id: '42' })).body.songs, [song]);
  assert.deepEqual((await post('/netease/artists', { id: '42' })).body.hotSongs, [song]);
  const audio = () => post('/kugou/audio', { hash });
  assert.deepEqual((await audio()).body.data, [{ hash, audio_name: 'Title', trans_param: { union_cover: cover } }]);
  assert.equal((await audio()).body.data[0].audio_name, 'Title');
  directCover = 'direct';
  assert.equal((await audio()).body.data[0].trans_param.union_cover, 'direct');
  assert.equal(lookups, 2);
  const album = await post('/kugou/album/songs', { id: '42', page: 1, pagesize: 30 });
  assert.deepEqual(album.body.data.songs, [{
    audio_info: { hash }, base: { audio_name: 'Title', author_name: 'Artist' }, album_info: { cover: 'cover' },
  }, {}]);
  const artist = await post('/kugou/artist/audios', { id: '42', sort: 'hot', pagesize: 30 });
  assert.deepEqual(artist.body.data, [{ hash, audio_name: 'Title', author_name: 'Artist', trans_param: {} }]);
  await post('/kugou/audio', { hash, cookie: {} }, 400);
  await post('/netease/song/detail', { ids: '42,43' }, 400);
});

test('验证要求和限流直接返回，错误响应仅包含业务状态', async t => {
  let calls = 0;
  mockTransport(t, async () => {
    calls++;
    if (calls === 1) return { status: 200, headers: { 'ssa-code': 'required', 'retry-after': '100' }, data: {} };
    if (calls === 3) return { status: 502, headers: {}, data: { error_code: '20018', msg: randomUUID() } };
    if (calls === 4) return { status: 400, headers: { 'retry-after': '135' }, data: { code: -460, msg: randomUUID() } };
    return { status: 200, headers: {}, data: { status: 0, errcode: 20028, msg: randomUUID() } };
  });
  const { post } = await start(t);
  const limited = await post('/kugou/login/qr/key', {}, 429);
  assert.equal(limited.headers.get('retry-after'), '100');
  assert.deepEqual(limited.body, { code: 429 });
  const rejected = await post('/kugou/login/qr/key', {}, 502);
  assert.deepEqual(rejected.body, { status: 0, error_code: 20028 });
  const expired = await post('/kugou/login/qr/key', {}, 502);
  assert.deepEqual(expired.body, { status: 0, error_code: 20018 });
  const blocked = await post('/netease/song/url', { id: '1', br: '128000' }, 502);
  assert.deepEqual(blocked.body, { code: -460 });
  assert.equal(blocked.headers.get('retry-after'), '135');
  assert.equal(calls, 4);
});

test('只开放固定路由和字段，拒绝未授权、跨平台和超大请求', async t => {
  let calls = 0;
  const unexpected = async () => { calls++; throw new Error(); };
  const { base, headers, post } = await start(t, { neteaseRequest: unexpected, kugouRequest: unexpected });
  assert.equal((await fetch(base + '/health')).status, 200);
  assert.equal((await fetch(base + '/kugou/login/qr/key', { method: 'POST' })).status, 403);
  assert.equal((await fetch(base + '/netease/lyric', { headers })).status, 405);
  await post('/netease/song/url/v1', {}, 404);
  await post('/kugou/login/qr/key', { platform: 'normal' }, 400);
  await post('/kugou/user/detail', { cookie: randomUUID() }, 400);
  await post('/netease/login/qr/key', { proxy: 'https://example.org' }, 400);
  await post('/netease/lyric', { id: '2', cookie: randomUUID() }, 400);
  await post('/netease/lyric', { id: '2', domain: 'https://example.org' }, 400);
  await post('/netease/song/url', { id: '2,3', br: '128000' }, 400);
  await post('/kugou/login/qr/key', { key: 'x'.repeat(32768) }, 413);
  assert.equal(calls, 0);
});
