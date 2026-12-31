let supported: boolean | undefined;

// A controller never creates a WebGL context, including during setup.
export function hasWebGL(): boolean {
  if (supported === undefined) {
    const context = document.createElement('canvas').getContext('webgl2');
    supported = context !== null;
    context?.getExtension('WEBGL_lose_context')?.loseContext();
  }
  return supported;
}
