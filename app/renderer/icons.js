'use strict';
/* Значки UniConnect: общие для окна и веб-панели. Все нарисованы здесь, на сетке 24×24.
   Каждый значок — рисунок (первая фигура — контур, фигуры с классом i-in — детали поверх силуэта) и второй слой: 1 — та же первая фигура,
   залитая целиком, или своя фигура, или пусто. Стиль задаётся на <html data-icons="…"> (looks.css): из этих слоёв получаются все одиннадцать.
   Классы i-… — как значок двигается под курсором (premium.css). */
const DOT = (x, y, r = 1.15) => `<circle class="i-in" cx="${x}" cy="${y}" r="${r}" fill="currentColor" stroke="none"/>`;
const ICONS = {
  shield: ['<path d="M12 2.7c2.3 1.8 4.9 2.8 7.6 3v5.2c0 4.8-3 8.4-7.6 10.4-4.6-2-7.6-5.6-7.6-10.4V5.7c2.7-.2 5.3-1.2 7.6-3z"/><path class="i-in i-draw" pathLength="1" d="M8.4 12l2.5 2.5 4.7-5"/>', 1],
  chart: ['<rect class="i-b1" x="3.4" y="12.4" width="4.4" height="8.2" rx="1.6"/><rect class="i-b2" x="9.8" y="7.8" width="4.4" height="12.8" rx="1.6"/><rect class="i-b3" x="16.2" y="3.4" width="4.4" height="17.2" rx="1.6"/>',
    '<rect x="3.4" y="12.4" width="4.4" height="8.2" rx="1.6"/><rect x="9.8" y="7.8" width="4.4" height="12.8" rx="1.6"/><rect x="16.2" y="3.4" width="4.4" height="17.2" rx="1.6"/>'],
  servers: ['<rect x="2.9" y="3.6" width="18.2" height="7.3" rx="2.6"/><rect x="2.9" y="13.1" width="18.2" height="7.3" rx="2.6"/>' + '<g class="i-blink">' + DOT(6.9, 7.25) + DOT(6.9, 16.75) + '</g><path class="i-in" d="M12.8 7.25h4.4M12.8 16.75h4.4"/>',
    '<rect x="2.9" y="3.6" width="18.2" height="7.3" rx="2.6"/><rect x="2.9" y="13.1" width="18.2" height="7.3" rx="2.6"/>'],
  apps: ['<rect x="3.3" y="3.3" width="7.2" height="7.2" rx="2.3"/><rect x="3.3" y="13.5" width="7.2" height="7.2" rx="2.3"/><rect x="13.5" y="13.5" width="7.2" height="7.2" rx="2.3"/><path class="i-turn90" d="M16 2.8a1.6 1.6 0 0 1 2.2 0L21.2 5.8a1.6 1.6 0 0 1 0 2.2l-3 3a1.6 1.6 0 0 1-2.2 0l-3-3a1.6 1.6 0 0 1 0-2.2z"/>',
    '<rect x="3.3" y="13.5" width="7.2" height="7.2" rx="2.3"/><path d="M16 2.8a1.6 1.6 0 0 1 2.2 0L21.2 5.8a1.6 1.6 0 0 1 0 2.2l-3 3a1.6 1.6 0 0 1-2.2 0l-3-3a1.6 1.6 0 0 1 0-2.2z"/>'],
  bolt: ['<path class="i-zap" d="M13.3 2.7L4.9 13c-.5.6-.1 1.5.7 1.5H11l-.9 6c-.2.9.9 1.4 1.4.7L19.2 11c.5-.6 0-1.5-.7-1.5H13l1.5-6.1c.2-.9-.7-1.4-1.2-.7z"/>', 1],
  routing: ['<circle cx="5.6" cy="18.3" r="2.6"/><circle cx="18.4" cy="5.7" r="2.6"/><path class="i-draw" pathLength="1" d="M8.4 18.3h7a3.15 3.15 0 0 0 0-6.3H8.6a3.15 3.15 0 0 1 0-6.3h7"/>', '<circle cx="5.6" cy="18.3" r="2.6"/><circle cx="18.4" cy="5.7" r="2.6"/>'],
  bridge: ['<path d="M2.6 12.7c2.3-1.2 3.8-3.6 4.6-7.2 1.4 5.8 8.2 5.8 9.6 0 .8 3.6 2.3 6 4.6 7.2v3H2.6z"/><path d="M7.2 5.5v13.8M16.8 5.5v13.8"/><path class="i-in" d="M12 10v5.4"/>', 1],
  chain: ['<path class="i-link1" d="M10 13.6a4.7 4.7 0 0 0 6.7.4l2.6-2.6a4.7 4.7 0 0 0-6.6-6.6l-1.5 1.5"/><path class="i-link2" d="M14 10.4a4.7 4.7 0 0 0-6.7-.4l-2.6 2.6a4.7 4.7 0 0 0 6.6 6.6l1.5-1.5"/>', ''],
  logs: ['<path d="M7 2.8h6l6 6v9.9a2.5 2.5 0 0 1-2.5 2.5H7a2.5 2.5 0 0 1-2.5-2.5V5.3A2.5 2.5 0 0 1 7 2.8z"/><path class="i-in" d="M13 3.2v3.6a2 2 0 0 0 2 2h3.6"/><path class="i-in i-move" d="M8.4 13.1h7.2M8.4 16.9h4.4"/>', 1],
  gear: ['<path class="i-spin" d="M10.37 5.19L10.45 2.73A9.4 9.4 0 0 1 13.55 2.73L13.63 5.19A7.0 7.0 0 0 1 15.66 6.03L17.46 4.35A9.4 9.4 0 0 1 19.65 6.54L17.97 8.34A7.0 7.0 0 0 1 18.81 10.37L21.27 10.45A9.4 9.4 0 0 1 21.27 13.55L18.81 13.63A7.0 7.0 0 0 1 17.97 15.66L19.65 17.46A9.4 9.4 0 0 1 17.46 19.65L15.66 17.97A7.0 7.0 0 0 1 13.63 18.81L13.55 21.27A9.4 9.4 0 0 1 10.45 21.27L10.37 18.81A7.0 7.0 0 0 1 8.34 17.97L6.54 19.65A9.4 9.4 0 0 1 4.35 17.46L6.03 15.66A7.0 7.0 0 0 1 5.19 13.63L2.73 13.55A9.4 9.4 0 0 1 2.73 10.45L5.19 10.37A7.0 7.0 0 0 1 6.03 8.34L4.35 6.54A9.4 9.4 0 0 1 6.54 4.35L8.34 6.03A7.0 7.0 0 0 1 10.37 5.19z"/><circle class="i-in" cx="12" cy="12" r="2.9"/>', 1],
  globe: ['<circle cx="12" cy="12" r="9.1"/><g class="i-in i-turn"><path d="M12 3c2.5 2.5 3.8 5.6 3.8 9s-1.3 6.5-3.8 9c-2.5-2.5-3.8-5.6-3.8-9S9.5 5.5 12 3z"/></g><path class="i-in" d="M3.6 9h16.8M3.6 15h16.8"/>', 1],
  palette: ['<path d="M12 2.9a9.1 9.1 0 0 0 0 18.2c1.4 0 2.1-1.1 1.8-2.2-.4-1.5.4-2.8 1.9-2.8h1.5a3.9 3.9 0 0 0 3.9-3.9C21.1 6.9 17 2.9 12 2.9z"/><g class="i-wiggle">' + DOT(7.3, 12) + DOT(9.3, 7.8) + DOT(14, 7) + DOT(17.1, 10.2) + '</g>', 1],
  wifi: ['<path class="i-w3" d="M2.6 8.9a14.3 14.3 0 0 1 18.8 0"/><path class="i-w2" d="M5.6 12.6a9.8 9.8 0 0 1 12.8 0"/><path class="i-w1" d="M8.7 16.1a5 5 0 0 1 6.6 0"/><circle cx="12" cy="19.4" r="1.3" fill="currentColor" stroke="none"/>', '<path d="M2.6 8.9a14.3 14.3 0 0 1 18.8 0L12 19.6z"/>'],
  refresh: ['<g class="i-spin"><path d="M20.2 10.6a8.5 8.5 0 0 0-14.9-3.9"/><path d="M4.9 2.9v4.3h4.3"/><path d="M3.8 13.4a8.5 8.5 0 0 0 14.9 3.9"/><path d="M19.1 21.1v-4.3h-4.3"/></g>', ''],
  gauge: ['<path d="M4.4 18.2a9.2 9.2 0 1 1 15.2 0"/><path class="i-needle" d="M12 13.6l4-4.6"/><circle cx="12" cy="13.6" r="1.7" fill="currentColor" stroke="none"/><path class="i-in" d="M6.4 13.4h.01M8.2 9.2h.01M12 7.4h.01"/>', '<path d="M4.4 18.2a9.2 9.2 0 1 1 15.2 0z"/>'],
  help: ['<circle cx="12" cy="12" r="9.1"/><path class="i-in" d="M9.4 9.6a2.7 2.7 0 0 1 5.2.8c0 1.8-2.6 2-2.6 3.7"/>' + DOT(12, 17, 1.25), 1],
  bulb: ['<path d="M8.9 16.2c-.3-1.3-1-2.1-1.8-3a6.3 6.3 0 1 1 9.8 0c-.8.9-1.5 1.7-1.8 3z"/><path class="i-in" d="M9.4 19h5.2M10.6 21.3h2.8"/>', 1],
  dots: ['<circle cx="5" cy="12" r="1.5" fill="currentColor" stroke="none"/><circle cx="12" cy="12" r="1.5" fill="currentColor" stroke="none"/><circle cx="19" cy="12" r="1.5" fill="currentColor" stroke="none"/>', ''],
  chevron: ['<path d="M6 9.2l5.3 5.2c.4.4 1 .4 1.4 0L18 9.2"/>', ''],
  plus: ['<path class="i-spin" d="M12 4.8v14.4M4.8 12h14.4"/>', ''],
  clip: ['<path d="M8 4.6H6.4A2.4 2.4 0 0 0 4 7v11.8a2.4 2.4 0 0 0 2.4 2.4h11.2a2.4 2.4 0 0 0 2.4-2.4V7a2.4 2.4 0 0 0-2.4-2.4H16"/><rect x="8" y="2.6" width="8" height="4.2" rx="1.5"/><path class="i-in i-move" d="M8.4 12.2h7.2M8.4 16.2h4.6"/>', '<rect x="4" y="4.6" width="16" height="16.6" rx="2.4"/>'],
  trash: ['<path d="M6 6.8l.9 11.9a2.5 2.5 0 0 0 2.5 2.3h5.2a2.5 2.5 0 0 0 2.5-2.3L18 6.8z"/><path class="i-lid" d="M3.8 6.8h16.4M9 6.6V4.7c0-.9.7-1.6 1.6-1.6h2.8c.9 0 1.6.7 1.6 1.6v1.9"/><path class="i-in" d="M10.2 11v5.6M13.8 11v5.6"/>', 1],
  lock: ['<rect x="4.4" y="10.3" width="15.2" height="10.9" rx="3"/><path class="i-shackle" d="M7.9 10.3V7.6a4.1 4.1 0 0 1 8.2 0v2.7"/>' + DOT(12, 14.9, 1.5) + '<path class="i-in" d="M12 15.4v2.2"/>', 1],
  unlock: ['<rect x="4.4" y="10.3" width="15.2" height="10.9" rx="3"/><path class="i-shackle" d="M7.9 10.3V7.6A4.1 4.1 0 0 1 15.8 6"/>' + DOT(12, 14.9, 1.5) + '<path class="i-in" d="M12 15.4v2.2"/>', 1],
  clock: ['<circle cx="12" cy="12" r="9.1"/><path class="i-in" d="M12 6.8V12"/><path class="i-in i-hand" d="M12 12l3.5 2.2"/>', 1],
  chip: ['<rect x="5.6" y="5.6" width="12.8" height="12.8" rx="3"/><rect class="i-in" x="9.4" y="9.4" width="5.2" height="5.2" rx="1.4"/><path d="M9.4 2.8v2.6M14.6 2.8v2.6M9.4 18.6v2.6M14.6 18.6v2.6M2.8 9.4h2.6M2.8 14.6h2.6M18.6 9.4h2.6M18.6 14.6h2.6"/>', 1],
  folder: ['<path d="M3 7.3A2.5 2.5 0 0 1 5.5 4.8h2.9c.8 0 1.5.4 2 1l.9 1.2h7.2A2.5 2.5 0 0 1 21 9.5v7.8a2.5 2.5 0 0 1-2.5 2.5h-13A2.5 2.5 0 0 1 3 17.3z"/><path class="i-in" d="M3.4 11.2h17.2"/>', 1],
  search: ['<circle cx="10.7" cy="10.7" r="7"/><path class="i-move" d="M20.6 20.6l-4.8-4.8"/><path class="i-in" d="M7.5 10.7a3.2 3.2 0 0 1 3.2-3.2"/>', 1],
  command: ['<rect x="9" y="9" width="6" height="6"/><path d="M9 9H6.6A2.6 2.6 0 1 1 9 6.4zM15 9h2.4A2.6 2.6 0 1 0 15 6.4zM9 15H6.6A2.6 2.6 0 1 0 9 17.6zM15 15h2.4a2.6 2.6 0 1 1-2.4 2.6z"/>', 1],
  sparkles: ['<path class="i-twinkle" d="M10.4 3.2c.7 4.4 2.6 6.3 7 7-4.4.7-6.3 2.6-7 7-.7-4.4-2.6-6.3-7-7 4.4-.7 6.3-2.6 7-7z"/><path class="i-twinkle2" d="M18.2 14.2c.3 2.1 1.3 3.1 3.4 3.4-2.1.3-3.1 1.3-3.4 3.4-.3-2.1-1.3-3.1-3.4-3.4 2.1-.3 3.1-1.3 3.4-3.4z"/>',
    '<path d="M10.4 3.2c.7 4.4 2.6 6.3 7 7-4.4.7-6.3 2.6-7 7-.7-4.4-2.6-6.3-7-7 4.4-.7 6.3-2.6 7-7z"/><path d="M18.2 14.2c.3 2.1 1.3 3.1 3.4 3.4-2.1.3-3.1 1.3-3.4 3.4-.3-2.1-1.3-3.1-3.4-3.4 2.1-.3 3.1-1.3 3.4-3.4z"/>'],
  rocket: ['<g class="i-lift"><path d="M13.7 4.9C16 3.4 18.7 3 20.3 3.3c.4 0 .6.3.7.7.2 1.6-.2 4.3-1.6 6.6-1.4 2.3-3.6 4.2-6.6 5.8l-4.9-4.9c1.6-3 3.5-5.2 5.8-6.6z"/><path d="M8 11.4l-3.9.4c1-2.4 2.8-3.8 5.6-3.9M12.7 16.2l-.4 3.9c2.4-1 3.8-2.8 3.9-5.6"/><circle class="i-in" cx="15.4" cy="8.8" r="1.7"/></g><path class="i-flame" d="M6.7 15.4c-1.7.6-2.6 2.5-2.9 5.1 2.6-.3 4.5-1.2 5.1-2.9"/>',
    '<path d="M13.7 4.9C16 3.4 18.7 3 20.3 3.3c.4 0 .6.3.7.7.2 1.6-.2 4.3-1.6 6.6-1.4 2.3-3.6 4.2-6.6 5.8l-4.9-4.9c1.6-3 3.5-5.2 5.8-6.6z"/>'],
  check: ['<path class="i-draw" pathLength="1" d="M4.6 12.8l4.2 4.2c.4.4 1 .4 1.4 0L19.4 7"/>', ''],
  x: ['<path d="M6.2 6.2l11.6 11.6M17.8 6.2L6.2 17.8"/>', ''],
  power: ['<path d="M6.5 6.9a8.2 8.2 0 1 0 11 0"/><path class="i-lift" d="M12 2.9v8.4"/>', '<circle cx="12" cy="13" r="8.2"/>'],
  sun: ['<circle cx="12" cy="12" r="4.3"/><g class="i-spin"><path d="M12 2.4v2.2M12 19.4v2.2M2.4 12h2.2M19.4 12h2.2M5.2 5.2l1.6 1.6M17.2 17.2l1.6 1.6M5.2 18.8l1.6-1.6M17.2 6.8l1.6-1.6"/></g>', 1],
  moon: ['<path class="i-wiggle" d="M20.6 14.3A8.9 8.9 0 1 1 9.7 3.4c.6-.2 1.1.4.8 1a7.2 7.2 0 0 0 9.1 9.1c.6-.3 1.2.2 1 .8z"/>', 1],
  play: ['<path class="i-move" d="M7.4 5.4c0-1.2 1.3-2 2.3-1.3l9.3 6.6c.9.6.9 2 0 2.6l-9.3 6.6c-1 .7-2.3 0-2.3-1.3z"/>', 1],
  download: ['<path d="M4 16.2v1.9a2.5 2.5 0 0 0 2.5 2.5h11a2.5 2.5 0 0 0 2.5-2.5v-1.9"/><path class="i-drop" d="M12 3.4v11.4M7.6 10.6l3.7 3.7c.4.4 1 .4 1.4 0l3.7-3.7"/>', ''],
  upload: ['<path d="M4 16.2v1.9a2.5 2.5 0 0 0 2.5 2.5h11a2.5 2.5 0 0 0 2.5-2.5v-1.9"/><path class="i-lift" d="M12 14.8V3.6M7.6 7.8l3.7-3.7c.4-.4 1-.4 1.4 0l3.7 3.7"/>', ''],
  eye: ['<path d="M2.6 12.9a1.9 1.9 0 0 1 0-1.8C4.4 7.8 7.8 5.4 12 5.4s7.6 2.4 9.4 5.7c.3.6.3 1.2 0 1.8-1.8 3.3-5.2 5.7-9.4 5.7s-7.6-2.4-9.4-5.7z"/><circle class="i-in i-pop" cx="12" cy="12" r="3"/>', 1],
  layers: ['<path d="M11.1 3.2a2 2 0 0 1 1.8 0l7.3 3.7c.7.4.7 1.4 0 1.8l-7.3 3.7a2 2 0 0 1-1.8 0L3.8 8.7c-.7-.4-.7-1.4 0-1.8z"/><path class="i-lift" d="M3.4 12.4l7.7 3.9a2 2 0 0 0 1.8 0l7.7-3.9"/><path class="i-lift2" d="M3.4 16.6l7.7 3.9a2 2 0 0 0 1.8 0l7.7-3.9"/>', 1],
  sliders: ['<path d="M3.6 6.6h8.7M17.7 6.6h2.7M3.6 12h2.7M11.7 12h8.7M3.6 17.4h10.7M19.7 17.4h.7"/><circle class="i-knob1" cx="15" cy="6.6" r="2.4"/><circle class="i-knob2" cx="9" cy="12" r="2.4"/><circle class="i-knob1" cx="17" cy="17.4" r="2.4"/>', '<circle cx="15" cy="6.6" r="2.4"/><circle cx="9" cy="12" r="2.4"/><circle cx="17" cy="17.4" r="2.4"/>'],
  wand: ['<path d="M3.7 18.1L14.2 7.6a1.7 1.7 0 0 1 2.4 0l.2.2a1.7 1.7 0 0 1 0 2.4L6.3 20.7a1.7 1.7 0 0 1-2.4 0l-.2-.2a1.7 1.7 0 0 1 0-2.4z"/><path class="i-in" d="M12 9.8l2.6 2.6"/><path class="i-twinkle" d="M19 14.4c.2 1.4.9 2.1 2.3 2.3-1.4.2-2.1.9-2.3 2.3-.2-1.4-.9-2.1-2.3-2.3 1.4-.2 2.1-.9 2.3-2.3zM8 2.9c.2 1.4.9 2.1 2.3 2.3-1.4.2-2.1.9-2.3 2.3-.2-1.4-.9-2.1-2.3-2.3C7.1 5 7.8 4.3 8 2.9z"/>', 1],
  bell: ['<g class="i-ring"><path d="M12 3a6.1 6.1 0 0 0-6.1 6.1c0 3.7-1 5.4-2 6.5-.7.8-.2 2 .9 2h14.4c1.1 0 1.6-1.2.9-2-1-1.1-2-2.8-2-6.5A6.1 6.1 0 0 0 12 3z"/><path d="M9.7 20.7a2.7 2.7 0 0 0 4.6 0"/></g>', 1],
  info: ['<circle cx="12" cy="12" r="9.1"/><path class="i-in" d="M12 11.2v5.3"/>' + DOT(12, 7.7, 1.25), 1],
  leaf: ['<path d="M5.3 18.7C3 11 8.6 3.8 20.2 3.8c0 11.6-7.2 17.2-14.9 14.9z"/><path class="i-in i-draw" pathLength="1" d="M3.7 20.3L14.3 9.7"/>', 1],
  send: ['<path class="i-lift" d="M20.3 3.2c.7-.2 1.3.4 1.1 1.1l-4.7 15.8c-.3.9-1.5 1-1.9.2l-3.9-7.3-7.3-3.9c-.8-.4-.7-1.6.2-1.9z"/><path class="i-in" d="M11 12.9l4.6-4.6"/>', 1],
  heart: ['<path class="i-beat" d="M12 20.3c-.4 0-.7-.1-1-.3C6.3 16.7 3 13.7 3 9.6a4.8 4.8 0 0 1 9-2.3 4.8 4.8 0 0 1 9 2.3c0 4.1-3.3 7.1-8 10.4-.3.2-.6.3-1 .3z"/>', 1],
  star: ['<path class="i-pop" d="M11 3.7c.4-.8 1.6-.8 2 0l2.1 4.4 4.8.7c.9.1 1.3 1.2.6 1.9l-3.5 3.4.8 4.8c.2.9-.8 1.6-1.6 1.2L12 17.9l-4.2 2.2c-.8.4-1.8-.3-1.6-1.2l.8-4.8-3.5-3.4c-.7-.7-.3-1.8.6-1.9l4.8-.7z"/>', 1],
  arrow: ['<path class="i-move" d="M4.8 12h14M13.4 6.4l5 4.9c.4.4.4 1 0 1.4l-5 4.9"/>', ''],
  keyboard: ['<rect x="2.5" y="5.6" width="19" height="12.8" rx="3"/><path class="i-in" d="M6.5 9.8h.01M10.2 9.8h.01M13.8 9.8h.01M17.5 9.8h.01M8 14.2h8"/>', 1],
  map: ['<path d="M9 4.3L4.3 6.1a1.6 1.6 0 0 0-1 1.5v10.6c0 .8.8 1.3 1.5 1L9 17.6l6 2.1 4.7-1.8c.6-.2 1-.8 1-1.5V5.8c0-.8-.8-1.3-1.5-1L15 6.4z"/><path class="i-in" d="M9 4.5v12.9M15 6.6v12.9"/>', 1],
  flame: ['<path class="i-beat" d="M12.2 2.8c.4 3.3 5.9 5.2 5.9 11.4a6.1 6.1 0 0 1-12.2 0c0-2.6 1.3-4.2 2.4-5.4.4-.4 1.1-.2 1.2.4.2 1 .6 1.7 1.3 2.1.5-2.6-.4-5.7 1.4-8.5z"/><path class="i-in" d="M12 20.1a2.9 2.9 0 0 1-2.8-3c0-1.6 1.5-2.3 2.8-3.8 1.3 1.5 2.8 2.2 2.8 3.8a2.9 2.9 0 0 1-2.8 3z"/>', 1],
  film: ['<rect x="2.8" y="4" width="18.4" height="16" rx="3"/><path class="i-in" d="M7.4 4.2v15.6M16.6 4.2v15.6M3 9.3h4.3M3 14.7h4.3M16.7 9.3H21M16.7 14.7H21"/>', 1],
  image: ['<rect x="2.8" y="4" width="18.4" height="16" rx="3"/><circle class="i-in i-pop" cx="8.6" cy="9.3" r="1.8"/><path class="i-in" d="M21 15.2l-3.9-3.9a1.6 1.6 0 0 0-2.3 0L6.2 19.8"/>', 1],
  type: ['<path d="M4.8 7.4V6.2c0-.7.5-1.2 1.2-1.2h12c.7 0 1.2.5 1.2 1.2v1.2M12 5v14M9 19h6"/>', ''],
  wave: ['<path class="i-move" d="M2.6 9.3c2.3-2.7 4.7-2.7 7 0s4.7 2.7 7 0c1.7-2 3.3-2.5 4.8-1.5"/><path d="M2.6 16c2.3-2.7 4.7-2.7 7 0s4.7 2.7 7 0c1.7-2 3.3-2.5 4.8-1.5"/>', ''],
  bubbles: ['<circle class="i-lift" cx="8.7" cy="14.3" r="5.6"/><circle class="i-pop" cx="17.3" cy="7" r="3.6"/><circle cx="18.3" cy="17.3" r="1.9"/><path class="i-in" d="M6 13.5a2.9 2.9 0 0 1 2.4-2.4"/>', '<circle cx="8.7" cy="14.3" r="5.6"/><circle cx="17.3" cy="7" r="3.6"/><circle cx="18.3" cy="17.3" r="1.9"/>'],
  code: ['<path class="i-link2" d="M8 7l-4.3 4.3a1 1 0 0 0 0 1.4L8 17"/><path class="i-link1" d="M16 7l4.3 4.3a1 1 0 0 1 0 1.4L16 17"/><path d="M13.6 4.4l-3.2 15.2"/>', ''],
  spark: ['<path class="i-pop" d="M12 2.7v4.5M12 16.8v4.5M2.7 12h4.5M16.8 12h4.5M5.4 5.4l3.1 3.1M15.5 15.5l3.1 3.1M5.4 18.6l3.1-3.1M15.5 8.5l3.1-3.1"/>', ''],
  grid: ['<rect x="3.2" y="3.2" width="17.6" height="17.6" rx="3.2"/><path class="i-in" d="M3.4 9.1h17.2M3.4 14.9h17.2M9.1 3.4v17.2M14.9 3.4v17.2"/>', 1],
  snow: ['<g class="i-spin"><path d="M12 2.7v18.6M3.9 7.3l16.2 9.4M20.1 7.3L3.9 16.7"/><path d="M9.5 4.7L12 7l2.5-2.3M9.5 19.3L12 17l2.5 2.3M4 11l3.2-1L6.5 6.7M20 13l-3.2 1 .7 3.3M20 11l-3.2-1 .7-3.3M4 13l3.2 1-.7 3.3"/></g>', ''],
  tv: ['<rect x="2.8" y="4.2" width="18.4" height="13.2" rx="3"/><path d="M8.4 20.8h7.2"/><path class="i-in i-move" d="M6.6 8.2h10.8M6.6 10.9h10.8M6.6 13.6h6.4"/>', 1],
  lamp: ['<path d="M9 17.2c0-2.5-3.2-3.3-3.2-7.3a6.2 6.2 0 0 1 12.4 0c0 4-3.2 4.8-3.2 7.3z"/><path d="M9.8 20.9h4.4"/><path class="i-in i-blink" d="M10 10.5l2 1.7 2-1.7M12 12.3v4.6"/>', 1],
  frame: ['<path d="M3.3 8V6.3a3 3 0 0 1 3-3H8M16 3.3h1.7a3 3 0 0 1 3 3V8M20.7 16v1.7a3 3 0 0 1-3 3H16M8 20.7H6.3a3 3 0 0 1-3-3V16"/><rect class="i-pop" x="8" y="8" width="8" height="8" rx="2"/>', '<rect x="8" y="8" width="8" height="8" rx="2"/>'],
  tree: ['<path d="M11.3 3.2a.9.9 0 0 1 1.4 0l4 5c.4.6 0 1.4-.7 1.4h-.6l3.2 4.2c.5.6 0 1.5-.7 1.5h-.9l1.7 2.4c.4.6 0 1.4-.8 1.4H6.1c-.8 0-1.2-.8-.8-1.4L7 15.3h-.9c-.7 0-1.2-.9-.7-1.5l3.2-4.2H8c-.7 0-1.1-.8-.7-1.4z"/><path d="M12 19.3v2"/><g class="i-blink">' + DOT(10.6, 12.2, .95) + DOT(13.8, 15.8, .95) + DOT(12.4, 7.4, .95) + '</g>', 1],
  dice: ['<rect class="i-wiggle" x="3.4" y="3.4" width="17.2" height="17.2" rx="4.6"/>' + DOT(8.3, 8.3, 1.3) + DOT(15.7, 8.3, 1.3) + DOT(12, 12, 1.3) + DOT(8.3, 15.7, 1.3) + DOT(15.7, 15.7, 1.3), 1],
  card: ['<rect x="2.8" y="4.8" width="18.4" height="14.4" rx="3.4"/><path class="i-in i-move" d="M6.8 9.6h6M6.8 14.6h10.4"/>', 1],
  button: ['<rect x="2.5" y="7" width="19" height="10" rx="5"/><path class="i-in i-move" d="M8.4 12h7.2"/>', 1],
  menu: ['<rect x="2.8" y="3.6" width="18.4" height="16.8" rx="3.4"/><path class="i-in" d="M9.2 3.8v16.4"/><path class="i-in" d="M5.8 8.2h.2M5.8 12h.2M5.8 15.8h.2"/>', 1],
  cursor: ['<path class="i-lift" d="M4.2 5.4c-.3-.8.5-1.6 1.3-1.3l13.9 5.2c.9.3.8 1.5 0 1.8l-5.6 1.8c-.3.1-.5.3-.6.6l-1.8 5.6c-.3.9-1.5 1-1.8.1z"/>', 1],
};

const ICON_W = { line: 1.7, duo: 1.75, shift: 1.75, solid: 1.75, thin: 1.2, bold: 2.4, sharp: 1.9, grad: 1.9, color: 1.8, tile: 1.9, glow: 1.85 };
// свой цвет у каждого значка — для стилей «Цветные» и «Плитки»
const ICON_HUES = { '#34c77b': 'shield leaf check tree play', '#5b8cff': 'chart servers folder download layers menu globe', '#a366f5': 'apps palette wand moon sparkles frame', '#f5a524': 'bolt star sun lamp key bell', '#18b6a6': 'routing map wifi refresh send', '#f0668a': 'bridge heart image film',
  '#7b87a0': 'logs gear chip code keyboard x type dots', '#f2743d': 'gauge flame rocket upload button', '#2aa9e8': 'info search snow wave bubbles tv cursor clip', '#e5484d': 'trash power', '#c98a2b': 'lock unlock clock', '#d45fe0': 'dice spark grid card chain' };
const HUE_OF = Object.fromEntries(Object.entries(ICON_HUES).flatMap(([c, names]) => names.split(' ').map((n) => [n, c])));
const firstShape = (s) => s.match(/<(?:path|rect|circle)[^>]*\/>/)[0].replace(/ class="[^"]*"/, '');
function iconSvg(name, size = 20) {
  const [s, f] = ICONS[name] ?? ICONS.dots, fill = f === 1 ? firstShape(s) : f;
  return `<svg class="ic${fill ? '' : ' nofill'}" data-i="${name}" style="--ih:${HUE_OF[name] ?? '#5b8cff'}" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${fill ? `<g class="ic-f" fill="currentColor" stroke="none">${fill}</g>` : ''}${s}</svg>`;
}
function icon(name, size = 20) {
  const el = document.createElement('span');
  el.className = 'ico-svg';
  el.innerHTML = iconSvg(name, size);
  return el;
}
// краска для стиля «Градиент»: общая на всю страницу, цвета берёт из темы
if (typeof document !== 'undefined') {
  const paintDefs = () => {
    if (document.getElementById('icdefs')) return;
    const el = document.createElement('div'); el.id = 'icdefs'; el.style.cssText = 'position:absolute;width:0;height:0;overflow:hidden';
    el.innerHTML = '<svg width="0" height="0" aria-hidden="true"><defs><linearGradient id="icgrad" gradientUnits="userSpaceOnUse" x1="3" y1="2" x2="21" y2="22"><stop offset="0" style="stop-color:var(--accent)"/><stop offset="1" style="stop-color:var(--accent2)"/></linearGradient></defs></svg>';
    document.body.append(el);
  };
  if (document.body) paintDefs(); else document.addEventListener('DOMContentLoaded', paintDefs);
}
