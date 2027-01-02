'use strict';

class GatewayError extends Error {
  constructor(status, body = { code: status }) {
    super(`Music gateway HTTP ${status}`);
    this.status = status;
    this.body = body;
  }
}

function isObject(value) {
  return value !== null && typeof value === 'object' && !Array.isArray(value);
}

function isID(value) {
  return typeof value === 'string' && /^[1-9]\d{0,18}$/.test(value);
}

function isKey(value) {
  return typeof value === 'string' && /^[\x21-\x7e]{1,512}$/.test(value);
}

function isKeyword(value) {
  return typeof value === 'string' && value.trim().length > 0 && Array.from(value).length <= 64 && !/\p{Cc}/u.test(value);
}

// 每个接口只接收 Flec 发出的字段，协议库的服务器、平台和网络选项由网关控制。
function route(fields, handle) {
  return (params, response) => {
    if (!isObject(params) || Object.keys(params).some(key => !Object.hasOwn(fields, key)) ||
        Object.entries(fields).some(([key, check]) => !check(params[key]))) {
      throw new GatewayError(400);
    }
    return handle(params, response);
  };
}

module.exports = { GatewayError, isObject, isID, isKey, isKeyword, route };
