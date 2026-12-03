'use strict';
/* Значки UniConnect: общие для окна и веб-панели.
   Каждый значок — контур (s) и заливка второго слоя (f). Стиль задаётся на <html data-icons="…">:
   line — только контур, duo — контур и полупрозрачная заливка, bold — толще и плотнее, glow — с подсветкой. */
const ICONS = {
  shield: ['<path d="M12 2.8l7.4 3v5.4c0 4.6-3.1 8.5-7.4 10-4.3-1.5-7.4-5.4-7.4-10V5.8L12 2.8z"/><path class="i-move" d="M8.8 12.1l2.2 2.2 4.3-4.4"/>',
    '<path d="M12 2.8l7.4 3v5.4c0 4.6-3.1 8.5-7.4 10-4.3-1.5-7.4-5.4-7.4-10V5.8L12 2.8z"/>'],
  chart: ['<path d="M3.8 4v16.2H20"/><path class="i-draw" pathLength="1" d="M7.3 15.4l3.6-4.4 3.1 2.6 5-6.3"/>',
    '<path d="M7.3 15.4l3.6-4.4 3.1 2.6 5-6.3v12.9H7.3z"/>'],
  servers: ['<rect x="3.5" y="3.8" width="17" height="7" rx="2.2"/><rect x="3.5" y="13.2" width="17" height="7" rx="2.2"/><path class="i-blink" d="M7.5 7.3h.01M7.5 16.7h.01"/><path d="M11 7.3h5.5M11 16.7h5.5"/>',
    '<rect x="3.5" y="3.8" width="17" height="7" rx="2.2"/>'],
  apps: ['<rect x="3.8" y="3.8" width="7" height="7" rx="2"/><rect class="i-pop" x="13.2" y="3.8" width="7" height="7" rx="3.5"/><rect x="3.8" y="13.2" width="7" height="7" rx="2"/><rect x="13.2" y="13.2" width="7" height="7" rx="2"/>',
    '<rect x="13.2" y="3.8" width="7" height="7" rx="3.5"/><rect x="3.8" y="13.2" width="7" height="7" rx="2"/>'],
  bolt: ['<path d="M13.2 2.5L4.8 13.4h6.4l-1 8.1 8.6-11.1h-6.5l.9-7.9z"/>', '<path d="M13.2 2.5L4.8 13.4h6.4l-1 8.1 8.6-11.1h-6.5l.9-7.9z"/>'],
  routing: ['<circle cx="6" cy="18.5" r="2.3"/><circle cx="18" cy="5.5" r="2.3"/><path class="i-draw" pathLength="1" d="M8.3 18.5h8.2a3.3 3.3 0 0 0 0-6.6h-9a3.3 3.3 0 0 1 0-6.6h8.2"/>',
    '<circle cx="6" cy="18.5" r="2.3"/><circle cx="18" cy="5.5" r="2.3"/>'],
  chain: ['<path d="M10 13.5a4.6 4.6 0 0 0 6.6.4l2.8-2.8a4.6 4.6 0 0 0-6.5-6.5l-1.6 1.6"/><path d="M14 10.5a4.6 4.6 0 0 0-6.6-.4l-2.8 2.8a4.6 4.6 0 0 0 6.5 6.5l1.6-1.6"/>', ''],
  logs: ['<path d="M7 2.8h6.8l5.2 5.2v11.1a2.1 2.1 0 0 1-2.1 2.1H7a2.1 2.1 0 0 1-2.1-2.1V4.9A2.1 2.1 0 0 1 7 2.8z"/><path d="M13.6 3v5.2h5.2"/><path class="i-move" d="M8.6 13h6.8M8.6 16.8h4.4"/>',
    '<path d="M7 2.8h6.8l5.2 5.2v11.1a2.1 2.1 0 0 1-2.1 2.1H7a2.1 2.1 0 0 1-2.1-2.1V4.9A2.1 2.1 0 0 1 7 2.8z"/>'],
  gear: ['<g class="i-spin"><path d="M12.2 2h-.4a2 2 0 0 0-2 2v.2a2 2 0 0 1-1 1.7l-.4.3a2 2 0 0 1-2 0l-.2-.1a2 2 0 0 0-2.7.7l-.2.4a2 2 0 0 0 .7 2.7l.2.1a2 2 0 0 1 1 1.7v.5a2 2 0 0 1-1 1.8l-.2.1a2 2 0 0 0-.7 2.7l.2.4a2 2 0 0 0 2.7.7l.2-.1a2 2 0 0 1 2 0l.4.3a2 2 0 0 1 1 1.7v.2a2 2 0 0 0 2 2h.4a2 2 0 0 0 2-2v-.2a2 2 0 0 1 1-1.7l.4-.3a2 2 0 0 1 2 0l.2.1a2 2 0 0 0 2.7-.7l.2-.4a2 2 0 0 0-.7-2.7l-.2-.1a2 2 0 0 1-1-1.8v-.5a2 2 0 0 1 1-1.7l.2-.1a2 2 0 0 0 .7-2.7l-.2-.4a2 2 0 0 0-2.7-.7l-.2.1a2 2 0 0 1-2 0l-.4-.3a2 2 0 0 1-1-1.7V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/></g>',
    '<circle cx="12" cy="12" r="3"/>'],
  globe: ['<circle cx="12" cy="12" r="9"/><g class="i-turn"><path d="M3 12h18"/><path d="M12 3c2.4 2.5 3.7 5.6 3.7 9s-1.3 6.5-3.7 9c-2.4-2.5-3.7-5.6-3.7-9S9.6 5.5 12 3z"/></g>',
    '<circle cx="12" cy="12" r="9"/>'],
  palette: ['<g class="i-wiggle"><path d="M12 3a9 9 0 1 0 0 18c1.1 0 1.8-.8 1.8-1.8 0-.5-.2-.9-.5-1.2-.3-.3-.5-.7-.5-1.2 0-1 .8-1.8 1.8-1.8H17a4 4 0 0 0 4-4c0-4.4-4-8-9-8z"/><circle cx="7.5" cy="11.5" r="1.1" fill="currentColor"/><circle cx="10.5" cy="7.5" r="1.1" fill="currentColor"/><circle cx="15.5" cy="7.5" r="1.1" fill="currentColor"/></g>',
    '<path d="M12 3a9 9 0 1 0 0 18c1.1 0 1.8-.8 1.8-1.8 0-.5-.2-.9-.5-1.2-.3-.3-.5-.7-.5-1.2 0-1 .8-1.8 1.8-1.8H17a4 4 0 0 0 4-4c0-4.4-4-8-9-8z"/>'],
  wifi: ['<path class="i-w3" d="M2.5 8.8a14.5 14.5 0 0 1 19 0"/><path class="i-w2" d="M5.5 12.4a10 10 0 0 1 13 0"/><path class="i-w1" d="M8.7 15.9a5 5 0 0 1 6.6 0"/><circle cx="12" cy="19.4" r="1.1" fill="currentColor"/>',
    '<path d="M2.5 8.8a14.5 14.5 0 0 1 19 0L12 19.4z"/>'],
  refresh: ['<g class="i-spin"><path d="M20.5 12a8.5 8.5 0 1 1-2.6-6.1"/><path d="M20.5 3.8v4.9h-4.9"/></g>', ''],
  gauge: ['<path d="M3.6 17a9 9 0 1 1 16.8 0"/><path class="i-needle" d="M12 14l4.2-4.2"/><circle cx="12" cy="14" r="1.4" fill="currentColor"/>', '<path d="M3.6 17a9 9 0 1 1 16.8 0z"/>'],
  dots: ['<circle cx="5" cy="12" r="1.4" fill="currentColor"/><circle cx="12" cy="12" r="1.4" fill="currentColor"/><circle cx="19" cy="12" r="1.4" fill="currentColor"/>', ''],
  chevron: ['<path d="M6 9l6 6 6-6"/>', ''],
  plus: ['<path class="i-spin" d="M12 5v14M5 12h14"/>', ''],
  clip: ['<rect x="8" y="2.8" width="8" height="4" rx="1.2"/><path d="M16 4.8h2a2 2 0 0 1 2 2v12.4a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6.8a2 2 0 0 1 2-2h2"/><path class="i-move" d="M8.5 12.5h7M8.5 16.3h4.5"/>',
    '<path d="M16 4.8h2a2 2 0 0 1 2 2v12.4a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6.8a2 2 0 0 1 2-2h2"/>'],
  trash: ['<path class="i-lid" d="M3.8 6.8h16.4M9 6.8V4.4a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2.4"/><path d="M6 6.8l1 12.6a2 2 0 0 0 2 1.8h6a2 2 0 0 0 2-1.8l1-12.6"/><path d="M10 11v6M14 11v6"/>',
    '<path d="M6 6.8l1 12.6a2 2 0 0 0 2 1.8h6a2 2 0 0 0 2-1.8l1-12.6z"/>'],
  lock: ['<rect x="4.8" y="10.6" width="14.4" height="10" rx="2.4"/><path class="i-shackle" d="M8 10.6V7.8a4 4 0 0 1 8 0v2.8"/><path d="M12 14.6v2"/>', '<rect x="4.8" y="10.6" width="14.4" height="10" rx="2.4"/>'],
  unlock: ['<rect x="4.8" y="10.6" width="14.4" height="10" rx="2.4"/><path class="i-shackle" d="M8 10.6V7.8a4 4 0 0 1 7.7-1.6"/><path d="M12 14.6v2"/>', '<rect x="4.8" y="10.6" width="14.4" height="10" rx="2.4"/>'],
  clock: ['<circle cx="12" cy="12" r="9"/><path class="i-hand" d="M12 7v5l3.2 2"/>', '<circle cx="12" cy="12" r="9"/>'],
  chip: ['<rect x="6" y="6" width="12" height="12" rx="2.4"/><rect x="9.5" y="9.5" width="5" height="5" rx="1"/><path d="M9.5 3v3M14.5 3v3M9.5 18v3M14.5 18v3M3 9.5h3M3 14.5h3M18 9.5h3M18 14.5h3"/>', '<rect x="9.5" y="9.5" width="5" height="5" rx="1"/>'],
  folder: ['<path d="M3 7.2a2.2 2.2 0 0 1 2.2-2.2h3.6l2.2 2.2h7.8A2.2 2.2 0 0 1 21 9.4v8.4a2.2 2.2 0 0 1-2.2 2.2H5.2A2.2 2.2 0 0 1 3 17.8z"/>', '<path d="M3 7.2a2.2 2.2 0 0 1 2.2-2.2h3.6l2.2 2.2h7.8A2.2 2.2 0 0 1 21 9.4v8.4a2.2 2.2 0 0 1-2.2 2.2H5.2A2.2 2.2 0 0 1 3 17.8z"/>'],
  search: ['<circle cx="10.8" cy="10.8" r="6.6"/><path class="i-move" d="M20.2 20.2l-4.6-4.6"/>', '<circle cx="10.8" cy="10.8" r="6.6"/>'],
  command: ['<path d="M9 6.5v11M15 6.5v11M6.5 9h11M6.5 15h11"/><path d="M9 9H7a2.5 2.5 0 1 1 2-2zM15 9h2a2.5 2.5 0 1 0-2-2zM9 15H7a2.5 2.5 0 1 0 2 2zM15 15h2a2.5 2.5 0 1 1-2 2z"/>', '<rect x="9" y="9" width="6" height="6"/>'],
  sparkles: ['<path class="i-twinkle" d="M11 3.2l1.8 4.9 4.9 1.8-4.9 1.8L11 16.6l-1.8-4.9-4.9-1.8 4.9-1.8z"/><path class="i-twinkle2" d="M18.6 14.6l.8 2.1 2.1.8-2.1.8-.8 2.1-.8-2.1-2.1-.8 2.1-.8z"/>',
    '<path d="M11 3.2l1.8 4.9 4.9 1.8-4.9 1.8L11 16.6l-1.8-4.9-4.9-1.8 4.9-1.8z"/><path d="M18.6 14.6l.8 2.1 2.1.8-2.1.8-.8 2.1-.8-2.1-2.1-.8 2.1-.8z"/>'],
  rocket: ['<g class="i-lift"><path d="M14.5 4.2c2.5-1 5-1.3 5.6-.7.6.6.3 3.1-.7 5.6-1.2 3-4 6-7.4 7.9l-3.9-3.9c1.9-3.4 4.9-6.2 6.4-8.9z"/><circle cx="15" cy="9" r="1.6"/><path d="M8.1 13.1l-3.4-.5 2.8-3.3 3.1.4M10.9 15.9l.5 3.4 3.3-2.8-.4-3.1"/></g><path class="i-flame" d="M6.6 17.4c-1.2 1.2-1.8 3.4-1.8 3.4s2.2-.6 3.4-1.8"/>',
    '<path d="M14.5 4.2c2.5-1 5-1.3 5.6-.7.6.6.3 3.1-.7 5.6-1.2 3-4 6-7.4 7.9l-3.9-3.9c1.9-3.4 4.9-6.2 6.4-8.9z"/>'],
  check: ['<path class="i-draw" pathLength="1" d="M4.8 12.6l4.6 4.6 9.8-10"/>', ''],
  x: ['<path d="M6 6l12 12M18 6L6 18"/>', ''],
  power: ['<path d="M12 3v8.2"/><path d="M6.4 6.6a8 8 0 1 0 11.2 0"/>', '<circle cx="12" cy="13" r="8"/>'],
  sun: ['<circle cx="12" cy="12" r="4"/><g class="i-spin"><path d="M12 2.5v2M12 19.5v2M4.6 4.6L6 6M18 18l1.4 1.4M2.5 12h2M19.5 12h2M4.6 19.4L6 18M18 6l1.4-1.4"/></g>', '<circle cx="12" cy="12" r="4"/>'],
  moon: ['<path class="i-wiggle" d="M20.4 14.4A8.5 8.5 0 1 1 9.6 3.6a6.8 6.8 0 0 0 10.8 10.8z"/>', '<path d="M20.4 14.4A8.5 8.5 0 1 1 9.6 3.6a6.8 6.8 0 0 0 10.8 10.8z"/>'],
  play: ['<path d="M7.5 4.8v14.4L19 12z"/>', '<path d="M7.5 4.8v14.4L19 12z"/>'],
  download: ['<path class="i-drop" d="M12 3.5v11.2M7.5 10.2l4.5 4.5 4.5-4.5"/><path d="M4 17.5v1.3A1.7 1.7 0 0 0 5.7 20.5h12.6a1.7 1.7 0 0 0 1.7-1.7v-1.3"/>', ''],
  eye: ['<path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z"/><circle class="i-pop" cx="12" cy="12" r="3"/>', '<circle cx="12" cy="12" r="3"/>'],
  layers: ['<path d="M12 3l9 4.8-9 4.8-9-4.8z"/><path class="i-lift" d="M3 12.2l9 4.8 9-4.8"/><path class="i-lift2" d="M3 16.4l9 4.8 9-4.8"/>', '<path d="M12 3l9 4.8-9 4.8-9-4.8z"/>'],
  sliders: ['<path d="M4 6.5h9M17 6.5h3M4 12h3M11 12h9M4 17.5h11M19 17.5h1"/><circle class="i-knob1" cx="15" cy="6.5" r="2"/><circle class="i-knob2" cx="9" cy="12" r="2"/><circle class="i-knob1" cx="17" cy="17.5" r="2"/>',
    '<circle cx="15" cy="6.5" r="2"/><circle cx="9" cy="12" r="2"/><circle cx="17" cy="17.5" r="2"/>'],
  wand: ['<path d="M4 20L15.5 8.5"/><path d="M14 7l3 3"/><path class="i-twinkle" d="M18.5 2.8l.7 1.9 1.9.7-1.9.7-.7 1.9-.7-1.9-1.9-.7 1.9-.7zM9 3.5l.5 1.3 1.3.5-1.3.5L9 7.1l-.5-1.3-1.3-.5 1.3-.5z"/>',
    '<path d="M18.5 2.8l.7 1.9 1.9.7-1.9.7-.7 1.9-.7-1.9-1.9-.7 1.9-.7z"/>'],
  bell: ['<g class="i-ring"><path d="M6 9.5a6 6 0 0 1 12 0c0 6 2.5 7.5 2.5 7.5h-17S6 15.5 6 9.5z"/><path d="M10.2 20.2a2 2 0 0 0 3.6 0"/></g>', '<path d="M6 9.5a6 6 0 0 1 12 0c0 6 2.5 7.5 2.5 7.5h-17S6 15.5 6 9.5z"/>'],
  info: ['<circle cx="12" cy="12" r="9"/><path d="M12 11v5.5"/><circle cx="12" cy="7.8" r="1.1" fill="currentColor"/>', '<circle cx="12" cy="12" r="9"/>'],
  leaf: ['<path d="M5 19c0-8 5-13.5 14.5-14.5C19 14 13.5 19 5 19z"/><path class="i-twinkle" d="M5 19l8.5-8.5"/>', '<path d="M5 19c0-8 5-13.5 14.5-14.5C19 14 13.5 19 5 19z"/>'],
  send: ['<path d="M21 3.5L10.5 13.5"/><path d="M21 3.5l-6.5 17-4-7-7-4z"/>', '<path d="M21 3.5l-6.5 17-4-7-7-4z"/>'],
  heart: ['<path class="i-beat" d="M12 20s-7.5-4.6-7.5-10.3A4.3 4.3 0 0 1 12 7.2a4.3 4.3 0 0 1 7.5 2.5C19.5 15.4 12 20 12 20z"/>', '<path d="M12 20s-7.5-4.6-7.5-10.3A4.3 4.3 0 0 1 12 7.2a4.3 4.3 0 0 1 7.5 2.5C19.5 15.4 12 20 12 20z"/>'],
  star: ['<path class="i-pop" d="M12 3.2l2.7 5.5 6 .9-4.4 4.2 1 6-5.3-2.9-5.3 2.9 1-6-4.4-4.2 6-.9z"/>', '<path d="M12 3.2l2.7 5.5 6 .9-4.4 4.2 1 6-5.3-2.9-5.3 2.9 1-6-4.4-4.2 6-.9z"/>'],
  arrow: ['<path class="i-move" d="M5 12h14M13.5 6.5L19 12l-5.5 5.5"/>', ''],
  keyboard: ['<rect x="2.8" y="6" width="18.4" height="12" rx="2.4"/><path d="M6.5 10h.01M9.5 10h.01M12.5 10h.01M15.5 10h.01M17.5 10h.01M7.5 14h9"/>', '<rect x="2.8" y="6" width="18.4" height="12" rx="2.4"/>'],
  map: ['<path d="M9 4.5L3.5 6.6v13l5.5-2.1 6 2.1 5.5-2.1v-13L15 6.6z"/><path d="M9 4.5v13M15 6.6v13"/>', '<path d="M9 4.5v13l6 2.1v-13z"/>'],
  flame: ['<path class="i-beat" d="M12 21c-3.6 0-6.3-2.6-6.3-6 0-3.8 3.3-5.6 3.8-9.6 2.6 1.4 4.3 3.7 4.6 6.3.9-.6 1.5-1.6 1.6-2.8 1.6 1.5 2.6 3.7 2.6 6.1 0 3.4-2.7 6-6.3 6z"/>',
    '<path d="M12 21c-3.6 0-6.3-2.6-6.3-6 0-3.8 3.3-5.6 3.8-9.6 2.6 1.4 4.3 3.7 4.6 6.3.9-.6 1.5-1.6 1.6-2.8 1.6 1.5 2.6 3.7 2.6 6.1 0 3.4-2.7 6-6.3 6z"/>'],
  film: ['<rect x="3.2" y="4" width="17.6" height="16" rx="2.4"/><path d="M7.5 4v16M16.5 4v16M3.2 9h4.3M3.2 15h4.3M16.5 9h4.3M16.5 15h4.3"/>', '<rect x="7.5" y="4" width="9" height="16"/>'],
  upload: ['<path class="i-lift" d="M12 15V3.8M7.5 8.3L12 3.8l4.5 4.5"/><path d="M4 17.5v1.3A1.7 1.7 0 0 0 5.7 20.5h12.6a1.7 1.7 0 0 0 1.7-1.7v-1.3"/>', ''],
  image: ['<rect x="3.2" y="4" width="17.6" height="16" rx="2.4"/><circle cx="9" cy="9.5" r="1.8"/><path d="M20.8 15.5l-4.6-4.6L6 20"/>', '<path d="M20.8 15.5l-4.6-4.6L6 20h12.4a2.4 2.4 0 0 0 2.4-2.4z"/>'],
  type: ['<path d="M5 7V5h14v2M12 5v14M9 19h6"/>', ''],
  wave: ['<path class="i-move" d="M2.5 9.5c2.4-2.6 4.6-2.6 7 0s4.6 2.6 7 0 3.4-2.2 5-.6"/><path d="M2.5 15.5c2.4-2.6 4.6-2.6 7 0s4.6 2.6 7 0 3.4-2.2 5-.6"/>', ''],
  bubbles: ['<circle class="i-lift" cx="8.5" cy="14.5" r="5"/><circle class="i-pop" cx="17" cy="7.5" r="3.3"/><circle cx="18" cy="17" r="1.8"/>', '<circle cx="8.5" cy="14.5" r="5"/><circle cx="17" cy="7.5" r="3.3"/>'],
  code: ['<path class="i-move" d="M8.5 7l-5 5 5 5M15.5 7l5 5-5 5"/><path d="M13.3 4.5l-2.6 15"/>', ''],
  spark: ['<path class="i-pop" d="M12 2.8v4.4M12 16.8v4.4M2.8 12h4.4M16.8 12h4.4M5.5 5.5l3 3M15.5 15.5l3 3M5.5 18.5l3-3M15.5 8.5l3-3"/>', ''],
  grid: ['<rect x="3.5" y="3.5" width="17" height="17" rx="2.4"/><path d="M3.5 9.2h17M3.5 14.8h17M9.2 3.5v17M14.8 3.5v17"/>', '<rect x="9.2" y="9.2" width="5.6" height="5.6"/>'],
};

const ICON_W = { line: 1.7, duo: 1.75, bold: 2.25, glow: 1.85 };
function iconSvg(name, size = 20) {
  const [s, f] = ICONS[name] ?? ICONS.dots;
  return `<svg class="ic" data-i="${name}" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${f ? `<g class="ic-f" fill="currentColor" stroke="none">${f}</g>` : ''}${s}</svg>`;
}
function icon(name, size = 20) {
  const el = document.createElement('span');
  el.className = 'ico-svg';
  el.innerHTML = iconSvg(name, size);
  return el;
}
