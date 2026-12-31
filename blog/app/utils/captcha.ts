import { getLanguage, $t } from './i18n';

/** 在服务端要求验证时显示独立控件，每次操作只接受当前窗口的一张凭据。 */
export function requestCaptcha(apiUrl: string): Promise<string> {
  const url = new URL(`${apiUrl.replace(/\/+$/, '')}/captcha/widget`, location.origin);
  url.searchParams.set('origin', location.origin);
  url.searchParams.set('lang', getLanguage().code);
  return new Promise((resolve, reject) => {
    const frame = document.createElement('iframe');
    frame.title = $t('captcha.required');
    frame.src = url.href;
    frame.style.cssText =
      'position:fixed;inset:0;width:100%;height:100%;border:0;z-index:2147483647';
    const close = (ticket?: string) => {
      clearTimeout(timer);
      window.removeEventListener('message', receive);
      frame.remove();
      if (ticket) resolve(ticket);
      else reject(new Error($t('captcha.cancelled')));
    };
    const receive = (event: MessageEvent) => {
      if (event.origin !== url.origin || event.source !== frame.contentWindow) return;
      if (event.data?.type === 'flec-captcha') close(event.data.ticket);
    };
    const timer = setTimeout(close, 180_000);
    window.addEventListener('message', receive);
    frame.onerror = () => close();
    document.body.append(frame);
    frame.focus();
  });
}
