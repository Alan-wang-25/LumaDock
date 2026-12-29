// 浏览器预览专用的本地示例应用与壁纸，打包 Windows 程序时排除本文件。
const wallpaper = document.createElement('div')
wallpaper.style.cssText = 'position:fixed;inset:0;z-index:-1;background:#769def url("wallpaper.svg") center/cover'
document.body.prepend(wallpaper)
const logo = (a,b,path) => artwork(a,b,'<g fill="white">'+path+'</g>')
const glyph = (a,b,path) => logo(a,b,'<path fill="none" stroke="#fff" stroke-width="4" stroke-linecap="round" stroke-linejoin="round" d="'+path+'"/>')
const textIcon = (a,b,label,color='white') => artwork(a,b,
  '<text x="32" y="44" text-anchor="middle" font-family="Arial,sans-serif" font-size="32" font-weight="bold" fill="'+color+'">'+label+'</text>')
const demo = [
  ['Google Chrome',artwork('#fff','#fdfdfd','<circle cx="32" cy="32" r="25" fill="#e93f33"/><path d="M10.35 19.5A25 25 0 0 0 32 57L43 38H21Z" fill="#1ca75d"/><path d="M32 57A25 25 0 0 0 53.65 19.5H32L43 38Z" fill="#f9c019"/><circle cx="32" cy="32" r="11.5" fill="#2186fa" stroke="white" stroke-width="2"/>')],
  ['微信',logo('#16e88b','#00bd53','<path d="M13 37Q1 28 12 17C24 6 46 14 45 27C32 24 21 34 25 43L18 41 11 45Z"/><path d="M50 49L52 54 45 51C25 54 19 34 35 29S65 40 50 49Z"/><g fill="#08c568"><circle cx="20" cy="23" r="2.2"/><circle cx="33" cy="23" r="2.2"/><circle cx="37" cy="37" r="1.7"/><circle cx="47" cy="37" r="1.7"/></g>')],
  ['Visual Studio Code',logo('#36bcff','#0471d5','<path d="M6 23L11 18L22 27L43 8L55 13V51L43 56L22 37L11 46L6 41L17 32ZM28 32L43 43V21Z" fill-rule="evenodd"/>')],
  ['记事本',artwork('#fff','#ececf0','<path d="M1 16Q1 1 16 1H48Q63 1 63 16Z" fill="#ffcb39"/><path stroke="#b3b4b8" d="M7 28H57M7 40H57M7 52H57"/>')],
  ['网易云音乐',glyph('#ff6c53','#ec0730','M36 10C24 11 23 21 33 27S42 45 32 45 18 30 31 25C48 18 58 44 40 52 18 62 3 33 19 20')],
  ['计算器',artwork('#70767e','#292a30','<rect x="10" y="10" width="44" height="11" rx="4" fill="#dae2e8"/>'+Array.from({length:12},(_,i)=>'<circle cx="'+(14+i%4*12)+'" cy="'+(29+Math.floor(i/4)*11)+'" r="4.3" fill="'+(i%4===3?'#ff9b26':'#efefef')+'"/>').join(''))],
  ['终端',glyph('#424551','#101219','M13 19L25 31 13 43M32 44H48')],
  ['WPS Office',logo('#ff735a','#f52348','<path d="M6 16H26L32 22 38 16H58L44 49H35L32 43 29 49H20ZM17 23L25 40 29 31 22 23ZM47 23H42L35 31 39 40Z" fill-rule="evenodd"/>')],
  ['Figma',artwork('#30313d','#171820','<path fill="#f24e1e" d="M32 8H24A8 8 0 0 0 24 24H32Z"/><path fill="#ff7262" d="M32 8H40A8 8 0 0 1 40 24H32Z"/><path fill="#a259ff" d="M32 24H24A8 8 0 0 0 24 40H32Z"/><circle cx="40" cy="32" r="8" fill="#1abcfe"/><path d="M32 40H24A8 8 0 1 0 32 48Z" fill="#0acf83"/>')],
  ['Excel',textIcon('#29ce8e','#107749','X')],
  ['Word',textIcon('#44adff','#2044c8','W')],
  ['PowerPoint',textIcon('#ff9665','#df3c1b','P')],
  ['Photoshop',textIcon('#11335a','#03172e','Ps','#50caff')],
  ['OneNote',textIcon('#d779f3','#6a1aba','N')],
  ['Spotify',artwork('#292e32','#15161c','<circle cx="32" cy="32" r="25" fill="#21d467"/><path d="M15 24Q32 18 49 26M18 32Q32 27 46 34M20 40Q32 36 43 42" fill="none" stroke="#191a1d" stroke-linecap="round" stroke-width="4"/>')],
  ['日历',artwork('#fff','#f3f4fa','<text x="32" y="19" fill="#f43b46" font-size="13" font-family="sans-serif" text-anchor="middle">周二</text><text x="32" y="52" font-size="37" font-family="Arial" text-anchor="middle">29</text>')],
  ['邮件',glyph('#54c8ff','#0a58f8','M10 17H54V48H10ZM10 18L32 35L54 18')],

['照片',artwork('#fff','#f9f9ff',Array.from({length:8},(_,i)=>'<rect x="25" y="5" width="14" height="25" rx="7" fill="hsl('+i*45+',85%,55%)" opacity=".82" transform="rotate('+i*45+' 32 32)"/>').join(''))],
  ['地图',glyph('#78e6c0','#009792','M10 19L24 13 40 20 54 14V45L40 51 24 44 10 50ZM24 14V44M40 20V50')],
  ['视频播放器',logo('#c48eff','#592bea','<path d="M22 13L51 32 22 51Z" stroke="white" stroke-width="4" stroke-linejoin="round"/>')],
  ['时钟',artwork('#343742','#090917','<circle cx="32" cy="32" r="26" fill="white"/><path d="M20 22L32 32 45 16" fill="none" stroke="#191f2e" stroke-linecap="round" stroke-width="3"/><path d="M32 32V54" stroke="#ff7721" stroke-width="1.5"/>')],
  ['天气',logo('#128afa','#83d9ff','<circle cx="24" cy="24" r="12" fill="#ffdc5a"/><path d="M17 47C4 47 5 29 19 29C24 15 43 16 46 29C59 29 60 47 47 47Z"/>')],
  ['相机',artwork('#dfe4e8','#9fa9b1','<rect x="8" y="16" width="48" height="35" rx="7" fill="#262831"/><circle cx="32" cy="33" r="13" fill="#344d79" stroke="#9ea5ae" stroke-width="3"/><circle cx="32" cy="33" r="8" fill="#0a1b3a"/><circle cx="50" cy="22" r="2" fill="#fbd467"/>')],
  ['OneDrive',logo('#34affc','#145add','<path d="M16 47C0 45 5 26 17 27C19 11 44 13 45 27C64 27 60 47 49 47Z"/>')]
]

const demoBase = ['文件资源管理器','下载','回收站','设置'].map((Name,i)=>({Name,ID:['files','downloads','trash','settings'][i]}))
const demoList = demo.map(([Name,src],i)=>{
  const ID = 'd'+i
  iconSet[ID] = src
  return {ID,Name}
})
iconSet.launcher = '../assets/luma.svg'
const demoPrefs = {Size:58,DockWidth:92,AutoFill:true,Excluded:[],Background:'glass',Zoom:true,Dark:false,AutoHide:false,
  Pins:['d0','d21','d15','d3','settings','d2','d6','d9']}
window.demoHost = function (event,data) {
  const show = window.lumaReceive
  const list = [...demoBase,...demoList]
  switch (event) {
    case 'ready':
      try { demoPrefs.Background = localStorage.getItem('lumadock.preview.background') || 'glass' } catch {}
      show('init',{prefs:demoPrefs,base:demoBase,hotkey:true})
      show('catalog',list)
      show('toggle')
      break
    case 'save':
      try { localStorage.setItem('lumadock.preview.background',data.prefs.Background) } catch {}
      break
    case 'scan': show('catalog',list); show('notice','预览列表已刷新'); break
    case 'taskbar': show('taskbar',{enabled:data.enabled,message:'预览模式 · 不会更改系统任务栏'}); break
    case 'launch': show('notice','预览模式 · '+list.find(a=>a.ID===data.id).Name); break
    case 'open': show('toggle'); break
    case 'quit': show('dismiss'); show('notice','预览模式 · 关闭此页面即可退出'); break
  }
}
