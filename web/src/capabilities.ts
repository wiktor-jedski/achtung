const hints = (navigator as Navigator & { userAgentData?: { mobile: boolean } }).userAgentData;
export const mobile = hints?.mobile || /Android|Mobile|iPad|iPhone|iPod/i.test(navigator.userAgent) ||
  matchMedia('(pointer: coarse)').matches;

export function hasWebGL(): boolean {
  const context = document.createElement('canvas').getContext('webgl2');
  context?.getExtension('WEBGL_lose_context')?.loseContext();
  return context !== null;
}
