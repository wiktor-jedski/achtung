import { Mode } from '../wire/arena_pb';

export function modeLabel(mode: Mode): string {
  switch (mode) {
    case Mode.KEYBOARD:
      return 'Keyboard';
    case Mode.TOUCH:
      return 'Touch';
    case Mode.CONTROLLER:
      return 'Controller';
    default:
      return 'Spectator';
  }
}

const KEY_NAMES: Record<string, string> = {
  Space: 'Space',
  Enter: 'Enter',
  Tab: 'Tab',
  Backspace: 'Backspace',
  Delete: 'Delete',
  Insert: 'Insert',
  Home: 'Home',
  End: 'End',
  PageUp: 'Page up',
  PageDown: 'Page down',
  ArrowLeft: 'Left arrow',
  ArrowRight: 'Right arrow',
  ArrowUp: 'Up arrow',
  ArrowDown: 'Down arrow',
  ShiftLeft: 'Left Shift',
  ShiftRight: 'Right Shift',
  ControlLeft: 'Left Ctrl',
  ControlRight: 'Right Ctrl',
  AltLeft: 'Left Alt',
  AltRight: 'Right Alt',
  MetaLeft: 'Left Meta',
  MetaRight: 'Right Meta',
  NumpadAdd: 'Num +',
  NumpadSubtract: 'Num -',
  NumpadMultiply: 'Num *',
  NumpadDivide: 'Num /',
  NumpadDecimal: 'Num .',
  NumpadEnter: 'Num Enter',
};

export function readableKey(code: string): string {
  if (!code) return 'Unbound';
  const known = KEY_NAMES[code];
  if (known) return known;
  if (code.startsWith('Key') && code.length === 4) return code.slice(3);
  if (code.startsWith('Digit') && code.length === 6) return code.slice(5);
  if (code.startsWith('Numpad')) return `Num ${code.slice(6)}`;
  if (code.startsWith('Arrow')) return code.slice(5);
  return code;
}

export function nextDefaultName(players: { name: string }[]): string {
  const used = new Set(players.map((p) => p.name.trim().toLowerCase()));
  let n = 1;
  while (used.has(`player ${n}`)) n += 1;
  return `Player ${n}`;
}

