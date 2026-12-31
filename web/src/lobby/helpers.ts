import { Mode, Phase, type Player, type RoomState } from '../wire/arena_pb';

export function modeLabel(mode: Mode): string {
  return mode === Mode.TOUCH ? 'Touch' : 'Keyboard';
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

export function isComputer(player: Player): boolean {
  return player.device === 0;
}

export function isConnected(player: Player, room: RoomState): boolean {
  return isComputer(player) || room.devices.some(d => d.id === player.device && d.connected);
}

export function needsKeys(player: Player, room: RoomState): boolean {
  return !isComputer(player) && (!player.leftKey || !player.rightKey) &&
    room.devices.some(d => d.id === player.device && d.mode === Mode.KEYBOARD);
}

export function canStart(room: RoomState): boolean {
  let ready = 0;
  let human = false;
  for (const player of room.players) {
    if (needsKeys(player, room)) {
      if (room.phase === Phase.LOBBY || !player.pending) return false;
      continue;
    }
    if (!isConnected(player, room)) continue;
    ready++;
    if (!isComputer(player)) human = true;
  }
  return human && ready >= 2;
}

