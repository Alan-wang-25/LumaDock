// 生成微光内置入口的矢量图标。

function artwork(top, bottom, content, radius = 15) {
  const svg = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64">' +
    '<defs><linearGradient id="g" x1="0" y1="0" x2=".25" y2="1"><stop stop-color="' + top +
    '"/><stop offset="1" stop-color="' + bottom + '"/></linearGradient></defs>' +
    (top ? '<rect x="1" y="1" width="62" height="62" rx="' + radius +
      '" fill="url(#g)" stroke="#fff" stroke-opacity=".4" stroke-width="1.2"/>' : '') +
    content + '</svg>'
  return 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg)
}

const iconSet = {
  files: artwork('#ffdc62','#ffaf22',
    '<path d="M1 13Q1 1 14 1H23L32 10H63V20H1Z" fill="#eb920d"/>' +
    '<path d="M6 20H58V43H6Z" fill="#fff6c9"/><path d="M1 26H63V47Q63 63 47 63H17Q1 63 1 47Z" fill="url(#g)"/>' +
    '<path d="M16 38Q32 49 48 38" fill="none" stroke="#8b5019" stroke-width="4" stroke-linecap="round"/><rect x="43" y="35" width="7" height="7" rx="2" fill="#8b5019"/>'),
  downloads: artwork('#6bdfff','#0277ee',
    '<path d="M32 12V41M20 29L32 41L44 29M14 43V50H50V43" fill="none" stroke="white" stroke-width="5.3" stroke-linecap="round" stroke-linejoin="round"/>'),
  trash: artwork('', '',
    '<path d="M9 11L15 55C16 64 48 64 49 55L55 11Z" fill="#e8eef6" fill-opacity=".91" stroke="#fff" stroke-width="2"/>' +
    '<ellipse cx="32" cy="11" rx="23" ry="7" fill="#a1afbe" stroke="#fff" stroke-width="3"/>' +
    '<path d="M20 10L29 0 38 8 45 3 47 13Q32 19 18 13Z" fill="#e6f9ff"/>' +
    '<path d="M25 33L31 24 37 33M38 35L43 44H33M29 44H20L25 36" stroke="#4893cf" stroke-width="3.6" stroke-linecap="round" fill="none"/>'),
  settings: artwork('#d6dbe4','#808992',
    '<g fill="#414855"><circle cx="32" cy="32" r="19"/>' +
    Array.from({length:12}, (_,i)=>'<rect x="28" y="8" width="8" height="11" rx="1.8" transform="rotate(' + i*30 + ' 32 32)"/>').join('') +
    '<circle cx="32" cy="32" r="14" fill="#c9d2df"/><circle cx="32" cy="32" r="10" fill="#559dfc" stroke="#485567" stroke-width="3"/></g>')
}
