'use strict';

const { AsyncLocalStorage } = require('node:async_hooks');
const axios = require('axios');
const { GatewayError } = require('./routes');

// 两个协议库都使用 axios，但会把上游的 HTTP 状态和响应头改写为自己的错误。
// 在进入协议库的响应处理前保留限流信息，并给同一次调用中的多次请求共用截止时间。
const calls = new AsyncLocalStorage();

axios.interceptors.request.use(config => {
  const call = calls.getStore();
  if (!call) return config;
  config.signal = call.signal;
  config.maxRedirects = 0;
  config.maxContentLength = 12 << 20;
  config.validateStatus = () => true;
  return config;
});

axios.interceptors.response.use(response => {
  const call = calls.getStore();
  if (!call) return response;
  const { status, headers, data } = response;
  const retry = headers['retry-after'];
  if (retry) {
    const seconds = /^\d+$/.test(retry) ? Number(retry) : Math.ceil((Date.parse(retry) - Date.now()) / 1000);
    if (seconds > 0) call.retry = Math.min(seconds, 86400);
  }
  if (headers['ssa-code'] || [405, 429, 509].includes(status)) {
    call.failure = new GatewayError(429);
  } else if (status === 401) {
    call.failure = new GatewayError(401);
  } else if (status !== 200) {
    // 部分上游会在 HTTP 错误体中给出授权过期、无音源或限流的业务码。
    const error = Number(data?.error_code) || Number(data?.errcode);
    const code = Number(data?.code);
    if (Number.isSafeInteger(error) && error !== 0) {
      call.failure = new GatewayError(502, { status: 0, error_code: error });
    } else if (Number.isSafeInteger(code) && code !== 200) {
      call.failure = new GatewayError(502, { code });
    } else {
      call.failure = new GatewayError(502);
    }
  }
  if (call.failure) throw call.failure;
  return response;
});

async function invoke(handler, params, response) {
  const abort = new AbortController();
  response.once('close', () => abort.abort());
  // 给慢速 DNS 和连接建立留出时间，在 Flec 的 15 秒请求截止前返回状态。
  const signal = AbortSignal.any([abort.signal, AbortSignal.timeout(14000)]);
  const call = { signal };
  try {
    return await calls.run(call, handler, params, response);
  } catch (error) {
    if (call.retry) response.setHeader('Retry-After', String(call.retry));
    if (signal.aborted) throw new GatewayError(504);
    throw call.failure || error;
  }
}

module.exports = { invoke };
