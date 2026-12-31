export default defineNuxtPlugin(() => {
  const handleLink = (event: MouseEvent) => {
    if (event.defaultPrevented || event.button > 1 || !(event.target instanceof Element)) return;
    const link = event.target.closest<HTMLAnchorElement>('a[href]');
    if (!link || link.hasAttribute('download') || link.id === 'outbound-confirm') return;
    const destination = externalDestination(link.href, location.origin);
    if (!destination) return;
    event.preventDefault();
    const path = outboundPath(destination.href);
    if (
      link.target === '_blank' ||
      event.button === 1 ||
      event.ctrlKey ||
      event.metaKey ||
      event.shiftKey
    ) {
      window.open(path, '_blank', 'noopener,noreferrer');
    } else {
      location.assign(path);
    }
  };
  useEventListener(document, 'click', handleLink);
  useEventListener(document, 'auxclick', handleLink);
});
