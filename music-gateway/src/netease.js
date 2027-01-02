'use strict';

const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const QRCode = require('qrcode');
const playlistTracks = require('NeteaseCloudMusicApi/module/playlist_track_all');
const cloudSearch = require('NeteaseCloudMusicApi/module/cloudsearch');
const songDetail = require('NeteaseCloudMusicApi/module/song_detail');
const album = require('NeteaseCloudMusicApi/module/album');
const artists = require('NeteaseCloudMusicApi/module/artists');
const { GatewayError, isID, isKey, isKeyword, route } = require('./routes');

function trackInfo({ id, name, ar, al, dt, artists, album, duration }, fallbackAlbum) {
  return {
    id, name, ar: (ar || artists)?.map(artist => ({ name: artist.name })),
    al: { picUrl: al?.picUrl || album?.picUrl || fallbackAlbum?.picUrl, name: al?.name || album?.name || fallbackAlbum?.name },
    dt: dt ?? duration,
  };
}

function loadRequest() {
  // 协议库在加载时读取系统临时目录中的 anonymous_token。使用本进程独立的空文件。
  const previous = process.env.TMPDIR;
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'flec-music-'));
  try {
    process.env.TMPDIR = dir;
    fs.writeFileSync(path.join(dir, 'anonymous_token'), '');
    // 库默认在请求失败时记录整份响应（含 Cookie）。统一由网关记录路由和状态码。
    require('NeteaseCloudMusicApi/util/logger').error = () => {};
    return require('NeteaseCloudMusicApi/util/request');
  } finally {
    if (previous === undefined) delete process.env.TMPDIR;
    else process.env.TMPDIR = previous;
    fs.rmSync(dir, { recursive: true });
  }
}

function isCookie(value) {
  return typeof value === 'string' && value.length > 0 && value.length <= 12 * 1024 && !/[\r\n]/.test(value);
}

function neteaseRoutes(request = loadRequest()) {
  async function post(uri, data, cookie = '', crypto = '') {
    const result = await request(uri, data, { cookie, crypto, randomCNIP: false }).catch(error => error);
    const code = Number(result?.body?.code);
    if (!Number.isSafeInteger(code)) throw new GatewayError(502);
    if (uri === '/api/login/qrcode/client/login' && [800, 801, 802, 803].includes(code)) return result;
    if (code !== 200) {
      const limited = [-460, 405, 429, 509].includes(code);
      throw new GatewayError(limited ? 429 : 502, { code });
    }
    return result;
  }

  // 动态仅查询公开曲目信息，账号授权只在实际播放时使用。
  function publicTracks(operation, field) {
    return route(operation === songDetail ? { ids: isID } : { id: isID }, async params => {
      const { body } = await operation(params, (uri, data) => post(uri, data));
      if (!Array.isArray(body[field])) throw new GatewayError(502);
      return { code: 200, [field]: body[field].map(track => trackInfo(track, body.album)) };
    });
  }

  return {
    '/netease/login/qr/key': route({}, async () => {
      const { body } = await post('/api/login/qrcode/unikey', { type: 3 });
      if (!isKey(body.unikey)) throw new GatewayError(502);
      return { code: 200, data: { unikey: body.unikey } };
    }),

    '/netease/login/qr/create': route({ key: isKey, qrimg: value => value === 'true' }, async ({ key }) => {
      const qrurl = `https://music.163.com/login?codekey=${encodeURIComponent(key)}`;
      return { code: 200, data: { qrurl, qrimg: await QRCode.toDataURL(qrurl) } };
    }),

    '/netease/login/qr/check': route({ key: isKey }, async ({ key }) => {
      const result = await post('/api/login/qrcode/client/login', { type: 3, key });
      const code = Number(result.body.code);
      if (code !== 803) return { code };
      const cookie = result.cookie.map(item => item.split(';', 1)[0]).join('; ');
      if (!isCookie(cookie)) throw new GatewayError(502);
      return { code, cookie };
    }),

    '/netease/login/status': route({ cookie: isCookie }, async ({ cookie }) => {
      const { body } = await post('/api/w/nuser/account/get', {}, cookie, 'weapi');
      const { profile } = body;
      if (profile === null) return { code: 301 };
      if (!profile?.userId) throw new GatewayError(502);
      const { userId, nickname, vipType } = profile;
      return { code: 200, data: { profile: { userId, nickname, vipType } } };
    }),

    '/netease/logout': route({ cookie: isCookie }, async ({ cookie }) => {
      await post('/api/logout', {}, cookie);
      return { code: 200 };
    }),

    '/netease/playlist/track/all': route({
      id: isID,
      limit: value => isID(value) && Number(value) <= 501,
      offset: value => value === '0' || (isID(value) && Number(value) < 10000),
    }, async params => {
      const { body } = await playlistTracks(params, (uri, data) => post(uri, data));
      return { code: 200, songs: body.songs.map(track => trackInfo(track)) };
    }),

    '/netease/song/detail': publicTracks(songDetail, 'songs'),
    '/netease/album': publicTracks(album, 'songs'),
    '/netease/artists': publicTracks(artists, 'hotSongs'),

    '/netease/cloudsearch': route({
      keywords: isKeyword, type: value => value === '1', limit: value => value === '20',
    }, async params => {
      const { body } = await cloudSearch(params, (uri, data) => post(uri, data));
      if (!body.result) throw new GatewayError(502);
      const songs = (body.result.songs ?? []).slice(0, 20).map(track => trackInfo(track));
      return { code: 200, result: { songs } };
    }),

    '/netease/lyric': route({ id: isID }, async ({ id }) => {
      const { body } = await post('/api/song/lyric', { id, tv: -1, lv: -1, rv: -1, kv: -1, _nmclfl: 1 });
      return { code: 200, lrc: { lyric: body.lrc?.lyric || '' } };
    }),

    '/netease/song/url': route({
      id: isID,
      br: value => value === '128000',
      cookie: value => value === undefined || isCookie(value),
    }, async ({ id, cookie }) => {
      const { body } = await post('/api/song/enhance/player/url', { ids: JSON.stringify([id]), br: 128000 }, cookie);
      const data = body.data.map(track => ({
        id: track.id, code: track.code, url: track.url, freeTrialInfo: track.freeTrialInfo == null ? null : {},
      }));
      return { code: 200, data };
    }),
  };
}

module.exports = { neteaseRoutes };
