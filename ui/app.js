// 管理预览中的应用搜索、分类、固定、Dock 背景选择与悬停交互。

'use strict'

const $ = id => document.getElementById(id)
const root = document.documentElement
const dock = $('dock'), panel = $('panel'), search = $('search')
const menu = $('menu'), options = $('options'), tip = $('tooltip')
const host = window.chrome?.webview
const send = (type, data = {}) => {
  if (host) host.postMessage(JSON.stringify({ type, ...data }))
  else window.demoHost(type, data)
}

const rules = [
  ['开发工具', /pycharm|visual studio|vscode|开发|终端|terminal|powershell|git\b|github|docker|postman|node\.js|idea|android studio|sublime|cursor|zed\b|命令提示|jetbrains|xterminal|python|数据库/i],
  ['社交', /聊天|微信|wechat|weixin|qq(?!音乐|music|浏览器)|teams|钉钉|dingtalk|飞书|telegram|discord|slack|zoom|whatsapp|腾讯会议/i],
  ['办公', /office|word|excel|powerpoint|outlook|邮件|钉盘|wps|onenote|notion|日历|calendar|便笺|笔记|记事本|notepad|文档|pdf|备忘录|chatgpt|豆包|copilot/i],
  ['影音', /音乐|music|视频|播放器|player|spotify|电视|剪辑|剪映|录音|vlc|电影|网易云|哔哩|bilibili|爱奇艺|播客/i],
  ['创意', /画图|paint|照片|相机|camera|photo|设计|illustrator|adobe|figma|blender|剪取|截图|snip|画板|canva|绘图/i],
  ['浏览器', /chrome|firefox|edge\b|浏览器|brave|opera|vivaldi|browser/i],
  ['工具', /工具|系统|设置|文件|压缩|资源|商店|时钟|计算器|安全|控制|地图|天气|管理|远程|电脑|助手|云盘|输入法|闹钟|服务|zip|rar|calculator|explorer|clock|store|windows|onedrive|连接|驱动|下载|回收站/i]
]
const categories = ['全部', '办公', '开发工具', '社交', '浏览器', '工具', '影音', '创意', '其他']
const fixed = ['files','launcher','downloads','trash']
const images = new Map(Object.entries(iconSet))
let apps = new Map(), prefs, tab = '全部', selected = -1, columns = 7
let scanning = false, pinned = [], suggested = [], dragged = null, hideTimer, noticeTimer
let hits = [], lastMask = '', frame, activeIcon
const byName = new Intl.Collator('zh-CN', {numeric:true, sensitivity:'base'})
const reduced = matchMedia('(prefers-reduced-motion: reduce)')

function clip() {
  if (!host || frame || !dock.childElementCount) return
  // 隐藏的 WebView 可能暂停动画帧，首次必须同步通知宿主显示窗口。
  const update = () => {
    frame = null
    const boxes = []
    function include(node, radius, pad = 0) {
      if (node.hidden) return
      const r = node.getBoundingClientRect()
      if (r.width > 0 && r.height > 0)
        boxes.push([r.left-pad, r.top-pad, r.right+pad, r.bottom+pad, radius+pad].map(Math.round))
    }
    if (!panel.hidden) {
      const x = (innerWidth-panel.offsetWidth)/2
      boxes.push([x-4,panel.offsetTop-4,x+panel.offsetWidth+4,panel.offsetTop+panel.offsetHeight+5,31])
    }
    include(dock, parseFloat(getComputedStyle(dock).borderRadius), 2)
    include($('handle'), 0)
    include(menu, 14, 3)
    include(tip, 10, 2)
    include($('toast'), 10, 2)
    if (activeIcon) {
      const r = dock.getBoundingClientRect()
      const a = activeIcon.offsetLeft + r.left + activeIcon.offsetWidth / 2
      const w = activeIcon.offsetWidth
      boxes.push([a-w*1.7, r.top-w*.55, a+w*1.7, r.bottom, 12])
      boxes.push([r.left-w*.45, r.top-5, r.right+w*.45, r.bottom, 18])
    }
    const mask = {width:innerWidth, height:innerHeight, panelOpen:!panel.hidden || !menu.hidden, boxes}
    const key = JSON.stringify(mask)
    if (key !== lastMask) {
      lastMask = key
      send('clip', {mask})
    }
  }
  if (!lastMask) update()
  else frame = requestAnimationFrame(update)
}

function notice(text) {
  $('toast').textContent = text
  $('toast').hidden = false
  clip()
  clearTimeout(noticeTimer)
  noticeTimer = setTimeout(() => { $('toast').hidden = true; clip() }, 2500)
}

function defaultPins() {
  const all = [...apps.values()].filter(a=>!fixed.includes(a.ID))
  const pins = []
  const prefer = [/chrome/i,/edge\b/i,/微信$|^wechat$|weixin/i,/^chatgpt$/i,/visual studio code|pycharm/i,
    /记事本|notepad/i,/音乐|spotify/i,/计算器|calculator/i,/终端|terminal/i,/设置/]
  for (const re of prefer) {
    const app = all.find(a=>re.test(a.Name) && !pins.includes(a.ID))
    if (app) pins.push(app.ID)
  }
  return pins
}

function loadCatalog(list, initial = false) {
  apps = new Map(list.map(a=>[a.ID, {
    ...a, group:rules.find(([,re])=>re.test(a.Name))?.[0] || '其他'
  }]))
  if (!initial && prefs.Pins === null && apps.size > 4) {
    prefs.Pins = defaultPins()
    save()
  }
  if (!initial && apps.size <= 4) notice('没有读到应用，可在偏好设置中重新扫描')
  redraw()
}

function art(app) {
  const el = document.createElement('span')
  el.className = 'art'
  el.dataset.id = app.ID
  if (app.ID === 'launcher' && $('launcherArt').content.querySelector('svg')) {
    el.append($('launcherArt').content.cloneNode(true))
  } else if (images.has(app.ID)) {
    const img = document.createElement('img')
    if (host && !Object.hasOwn(iconSet,app.ID)) el.classList.add('native')
    img.draggable = false
    img.alt = ''
    img.src = images.get(app.ID)
    el.append(img)
  } else {
    const n = app.Name.codePointAt(0) % 360
    el.classList.add('letter')
    el.textContent = Array.from(app.Name)[0].toUpperCase()
    el.style.background = 'linear-gradient(155deg,hsl('+n+' 77% 70%),hsl('+(n+25)+' 72% 45%))'
  }
  return el
}

function launch(id) {
  if (id === 'launcher') {
    send('open')
    return
  }
  dismiss()
  send('launch',{id})
}

function buttonFor(app, inDock = false) {
  const btn = document.createElement('button')
  btn.dataset.id = app.ID
  btn.setAttribute('aria-label', app.Name)
  btn.append(art(app))
  if (!inDock) {
    btn.className = 'tile'
    btn.title = app.Name
    const label = document.createElement('span')
    label.textContent = app.Name
    label.className = 'caption'
    btn.append(label)
  } else {
    if (app.ID === 'launcher') btn.classList.toggle('active', !panel.hidden)
  }
  btn.onclick = () => launch(app.ID)
  btn.oncontextmenu = e => {
    e.preventDefault()
    e.stopPropagation()
    showMenu(app,e.clientX,e.clientY)
  }
  if (!fixed.includes(app.ID)) {
    btn.draggable = true
    btn.ondragstart = e => {
      dragged = app.ID
      e.dataTransfer.setData('text/plain',app.Name)
      e.dataTransfer.effectAllowed = 'move'
      shrink()
      dock.classList.add('dragging')
    }
    btn.ondragend = endDrag
  }
  return btn
}

function showList() {
  const query = search.value.trim().toLowerCase().split(/\s+/).filter(Boolean)
  const all = !query.length && tab === '全部'
  $('clear').hidden = !search.value
  for (const btn of $('categories').children) btn.setAttribute('aria-pressed',btn.textContent===tab)
  const subset = [...apps.values()].filter(a => (tab==='全部' || a.group===tab) &&
    query.every(word => a.Name.toLowerCase().includes(word)))
  subset.sort((a,b)=>byName.compare(a.Name,b.Name))
  const first = all ? pinned.slice(0, columns) : []
  $('pins').replaceChildren(...first.map(id=>buttonFor(apps.get(id))))
  $('apps').replaceChildren(...subset.filter(a=>!first.includes(a.ID)).map(a=>buttonFor(a)))
  hits = Array.from($('list').querySelectorAll('.tile'))
  selected = -1
  $('list').scrollTop = 0
  $('empty').hidden = hits.length !== 0
  $('empty').textContent = scanning ? '正在读取应用…' : query.length ? '没有找到匹配的应用' : '这个分类里还没有应用'
}

function redraw() {
  if (!prefs) return
  shrink()
  pinned = (prefs.Pins || []).filter(id=>apps.has(id) && !fixed.includes(id))
  const limit = Math.min(innerWidth-24,Math.floor(innerWidth*(prefs.DockWidth || 100)/100))
  const length = (n,size) => {
    const gap = Math.round(size*.28)
    return (n+pinned.length+4)*(size+gap)+gap+Math.floor(size/3)+(n ? Math.floor(size/2) : 0)
  }
  let size = prefs.Size
  suggested = []
  if (prefs.AutoFill) {
    for (const id of apps.keys()) {
      if (pinned.length+suggested.length >= 32 || length(suggested.length+1,size)>limit) break
      if (!fixed.includes(id) && !pinned.includes(id) && !prefs.Excluded.includes(id)) suggested.push(id)
    }
  }
  while (size>1 && length(suggested.length,size)>limit) size--
  const gap = Math.round(size*.28)
  const items = ['files','launcher',...pinned,...suggested,'downloads','trash']
  const launcher = {ID:'launcher', Name:'应用程序'}
  dock.replaceChildren(...items.flatMap(id=>{
    const button = buttonFor(id === 'launcher' ? launcher : apps.get(id), true)
    if (id !== 'downloads' && id !== suggested[0]) return [button]
    const divider = document.createElement('span')
    divider.className = 'divider'
    divider.style.marginInline = (Math.floor(size/(id === 'downloads' ? 3 : 2))-gap-1)/2+'px'
    return [divider,button]
  }))
  dock.style.width = length(suggested.length,size)+'px'
  dock.style.paddingInline = Math.max(0,gap-1)+'px'
  dock.dataset.background = prefs.Background
  root.style.setProperty('--size',size + 'px')
  columns = Math.max(2,Math.min(7,Math.floor((innerWidth - 56)/98)))
  root.style.setProperty('--columns',columns)
  if (!panel.hidden) showList()
  clip()
}

function save() {
  send('save',{prefs})
}

function pin(id, before) {
  if (fixed.includes(id)) return
  if (!pinned.includes(id) && pinned.length >= Math.min(32,Math.floor((innerWidth-68)/35)-4)) {
    notice('Dock 已满，请先移除一个图标')
    return
  }
  if (id===before && pinned.includes(id)) return
  const next = pinned.filter(p=>p!==id)
  const i = next.indexOf(before)
  next.splice(i<0 ? next.length : i,0,id)
  prefs.Pins = next
  prefs.Excluded = prefs.Excluded.filter(p=>p!==id)
  save()
  redraw()
}

function unpin(id) {
  prefs.Pins = pinned.filter(p=>p!==id)
  if (!prefs.Excluded.includes(id)) prefs.Excluded.push(id)
  save()
  redraw()
}

function endDrag() {
  dragged = null
  dock.classList.remove('dragging')
  dock.querySelector('.target')?.classList.remove('target')
  scheduleHide()
}

function dropTarget(x) {
  return Array.from(dock.querySelectorAll('button')).find(b =>
    b.dataset.id === (suggested[0] || 'downloads') ||
    pinned.includes(b.dataset.id) && x < b.getBoundingClientRect().left + b.offsetWidth / 2)
}

dock.ondragover = e => {
  if (!dragged) return
  e.preventDefault()
  e.dataTransfer.dropEffect = 'move'
  dock.querySelector('.target')?.classList.remove('target')
  dropTarget(e.clientX)?.classList.add('target')
}
dock.ondrop = e => {
  if (!dragged) return
  e.preventDefault()
  const target = dropTarget(e.clientX)?.dataset.id
  const id = dragged
  endDrag()
  pin(id,target)
}
document.addEventListener('dragover',e=>e.preventDefault())
document.addEventListener('drop',e=>e.preventDefault())

// 预览与原生 Dock 一样按指针距离放大，鼠标事件只更新目标位置。
let hoverX = null, hoverFrame = 0, lastTime = 0, labelTimer
const poses = new WeakMap()

function scheduleHover() {
  if (hoverFrame) return
  if (!lastTime) lastTime = performance.now()
  hoverFrame = requestAnimationFrame(animateHover)
}

function animateHover(now) {
  hoverFrame = 0
  const elapsed = Math.max(0,now-lastTime)
  const buttons = Array.from(dock.querySelectorAll('button'))
  if (!buttons.length) { lastTime = 0; return }
  const size = buttons[0].offsetWidth
  const zoom = hoverX !== null && prefs.Zoom && !reduced.matches && size >= 28
  const blend = reduced.matches ? 1 : 1-Math.exp(-elapsed/(zoom ? 32 : 45))
  const centers = buttons.map(btn=>btn.offsetLeft+size/2)
  const focus = Math.max(centers[0],Math.min(centers.at(-1),hoverX))
  let moving = false
  buttons.forEach((btn,i)=>{
    const pose = poses.get(btn) || {grow:0,shift:0}
    const distance = zoom ? (centers[i]-focus)/(size*1.28) : 4
    const q = distance*distance
    const grow = q<16 ? .41*size*Math.exp(-1.07*q) : 0
    const shift = q<16 ? .25*size*distance*Math.exp(.38*(1-q)) : 0
    if (grow===pose.grow && shift===pose.shift) return
    pose.grow += (grow-pose.grow)*blend
    pose.shift += (shift-pose.shift)*blend
    if (Math.abs(pose.grow-grow)<.12 && Math.abs(pose.shift-shift)<.12) {
      pose.grow = grow
      pose.shift = shift
    } else moving = true
    poses.set(btn,pose)
    btn.firstChild.style.transform = size && (pose.grow || pose.shift)
      ? 'translateX('+pose.shift+'px) scale('+(1+pose.grow/size)+')' : ''
  })
  lastTime = moving ? now : 0
  if (moving) scheduleHover()
}

function magnify(event) {
  if (!menu.hidden || dragged) return
  const rect = dock.getBoundingClientRect()
  const x = event.clientX - rect.left - dock.clientLeft
  if (hoverX===x) return
  hoverX = x
  const buttons = Array.from(dock.querySelectorAll('button'))
  const distance = btn=>Math.abs(btn.offsetLeft+btn.offsetWidth/2-x)
  const btn = buttons.reduce((a,b)=>distance(a)<=distance(b)?a:b)
  if (activeIcon!==btn || tip.hidden) {
    activeIcon = btn
    tip.hidden = true
    clearTimeout(labelTimer)
    labelTimer = setTimeout(()=>{
      tip.textContent = btn.getAttribute('aria-label')
      tip.hidden = false
      const center = rect.left+btn.offsetLeft+btn.offsetWidth/2
      const lift = prefs.Zoom && !reduced.matches ? btn.offsetWidth*.36 : 0
      tip.style.left = Math.max(4,Math.min(innerWidth-tip.offsetWidth-4,center-tip.offsetWidth/2))+'px'
      tip.style.top = (rect.top-tip.offsetHeight-lift-6)+'px'
      clip()
    },90)
    clip()
  }
  scheduleHover()
}

function shrink() {
  clearTimeout(labelTimer)
  activeIcon = hoverX = null
  tip.hidden = true
  scheduleHover()
  clip()
}

function reveal() {
  clearTimeout(hideTimer)
  $('handle').hidden = true
  dock.hidden = false
  clip()
}
function scheduleHide() {
  clearTimeout(hideTimer)
  if (!prefs.AutoHide || !panel.hidden || !menu.hidden || dragged) return
  hideTimer = setTimeout(()=>{
    if (dock.matches(':hover') || dragged || !panel.hidden || !menu.hidden) return
    shrink()
    dock.hidden = true
    $('handle').hidden = false
    clip()
  },850)
}
$('handle').onpointerenter = () => { reveal(); scheduleHide() }
$('handle').onclick = () => send('open')
dock.onpointerenter = reveal
dock.onpointermove = magnify
dock.onpointerleave = () => { shrink(); scheduleHide() }

function closeMenu() {
  menu.hidden = true
  clip()
  scheduleHide()
}

function showMenu(app,x,y) {
  shrink()
  reveal()
  send('focus')
  menu.replaceChildren()
  const add = (text,action) => {
    const button = document.createElement('button')
    button.textContent = text
    button.onclick = () => { closeMenu(); action() }
    menu.append(button)
  }
  if (app) {
    add('打开',()=>launch(app.ID))
    if (!fixed.includes(app.ID)) {
      if (!pinned.includes(app.ID)) add('固定到 Dock',()=>pin(app.ID))
      if (pinned.includes(app.ID) || suggested.includes(app.ID)) add('从 Dock 移除',()=>unpin(app.ID))
    }
  }
  if (!$('autoHideTaskbar').disabled) {
    add(prefs.AutoHideTaskbar ? '恢复原任务栏设置' : '自动隐藏系统任务栏', () => setTaskbar(!prefs.AutoHideTaskbar))
  }
  add('偏好设置',()=>openPanel(true))
  add('退出微光',()=>send('quit'))
  menu.hidden = false
  menu.style.left = Math.min(x,innerWidth-menu.offsetWidth-10)+'px'
  menu.style.top = Math.max(4,Math.min(y,innerHeight-menu.offsetHeight-10))+'px'
  clip()
}
document.oncontextmenu = e => {
  e.preventDefault()
  if (e.target.closest('#dock')) showMenu(null,e.clientX,e.clientY)
}
document.onpointerdown = e => {
  if (!menu.hidden && !menu.contains(e.target)) closeMenu()
  if (!options.hidden && !options.contains(e.target) && !e.target.closest('#more')) options.hidden=true
  if (!panel.hidden && !e.target.closest('#panel,#dock,#menu')) dismiss()
}
function openPanel(settings=false) {
  reveal()
  shrink()
  $('toast').hidden = true
  panel.hidden = false
  options.hidden = !settings
  search.value = ''
  tab = '全部'
  dock.querySelector('[data-id="launcher"]').classList.add('active')
  showList()
  if (!settings) search.focus()
  clip()
}
function dismiss() {
  endDrag()
  shrink()
  options.hidden = panel.hidden = true
  dock.querySelector('[data-id="launcher"]')?.classList.remove('active')
  closeMenu()
}

for (const group of categories) {
  const button = document.createElement('button')
  button.textContent = group
  button.onclick = () => {
    tab = group
    search.value = ''
    showList()
    search.focus()
  }
  $('categories').append(button)
}
search.oninput = () => { tab = '全部'; showList() }
$('clear').onclick = () => { search.value = ''; showList(); search.focus() }
$('more').onclick = () => { options.hidden = !options.hidden }
$('done').onclick = () => { options.hidden=true; search.focus() }
$('quit').onclick = () => send('quit')
$('refresh').onclick = () => { send('scan'); options.hidden=true; search.focus() }
$('size').oninput = () => {
  prefs.Size = +$('size').value
  $('sizeLabel').textContent = prefs.Size + ' px'
  redraw()
}
$('size').onchange = save
$('width').oninput = () => {
  prefs.DockWidth = +$('width').value
  $('widthLabel').textContent = prefs.DockWidth + '%'
  redraw()
}
$('width').onchange = save
$('background').onchange = event => {
  prefs.Background = event.target.value
  dock.dataset.background = prefs.Background
  save()
}
$('autoFill').onchange = () => {
  prefs.AutoFill = $('autoFill').checked
  save()
  redraw()
}
function setTaskbar(enabled) {
  $('autoHideTaskbar').disabled = true
  send('taskbar', {enabled})
}
$('autoHideTaskbar').onchange = e => setTaskbar(e.target.checked)
for (const key of ['Zoom','AutoHide','Dark']) {
  const input = $(key[0].toLowerCase()+key.slice(1))
  input.onchange = () => {
    prefs[key] = input.checked
    root.classList.toggle('dark',prefs.Dark)
    save()
  }
}

document.onkeydown = e => {
  if (e.isComposing || e.keyCode===229) return
  if (host && (e.key==='F5' || (e.ctrlKey && e.code==='KeyR'))) {
    e.preventDefault()
    send('scan')
    return
  }
  if (e.key==='Escape') {
    if (!menu.hidden) closeMenu()
    else if (!options.hidden) $('done').click()
    else dismiss()
    return
  }
  if (e.ctrlKey && e.altKey && e.code==='Space') {
    if (!host) send('open')
    return
  }
  if (panel.hidden || !options.hidden || !menu.hidden || !hits.length || e.target!==search) return
  const delta = {ArrowLeft:-1,ArrowRight:1,ArrowDown:columns,ArrowUp:-columns}[e.key]
  if (e.key==='Enter') {
    e.preventDefault()
    hits[Math.max(selected,0)].click()
  } else if (delta) {
    if (search.value && selected<0 && Math.abs(delta)===1) return
    e.preventDefault()
    hits[selected]?.classList.remove('selected')
    selected = selected<0 ? 0 : Math.min(hits.length-1, Math.max(0,selected+delta))
    hits[selected].classList.add('selected')
    hits[selected].scrollIntoView({block:'nearest'})
  }
}

window.lumaReceive = (event,data) => {
  switch (event) {
    case 'init':
      prefs = data.prefs
      prefs.AutoFill ??= true
      prefs.Excluded ??= []
      $('autoFill').checked = prefs.AutoFill
      $('hotkey').textContent = data.hotkey ? 'Ctrl + Alt + 空格' : '快捷键已被占用'
      $('zoom').checked = prefs.Zoom
      $('width').value = prefs.DockWidth
      $('widthLabel').textContent = prefs.DockWidth + '%'
      const choices = Array.from($('background').querySelectorAll('input'))
      const background = choices.find(input=>input.value===prefs.Background)
        || choices.find(input=>input.value===(prefs.Frost===false ? 'gray' : 'glass'))
      background.checked = true
      prefs.Background = background.value
      $('autoHide').checked = prefs.AutoHide
      $('autoHideTaskbar').checked = Boolean(prefs.AutoHideTaskbar)
      $('dark').checked = prefs.Dark
      $('size').value = prefs.Size
      $('sizeLabel').textContent = prefs.Size+' px'
      root.classList.toggle('dark',prefs.Dark)
      loadCatalog(data.base,true)
      scheduleHide()
      break
    case 'taskbar':
      prefs.AutoHideTaskbar = data.enabled
      $('autoHideTaskbar').checked = data.enabled
      $('autoHideTaskbar').disabled = false
      if (data.message) notice(data.message)
      break
    case 'scanning':
      scanning = data
      $('refresh').disabled = scanning
      $('refresh').textContent = data ? '刷新中…' : '刷新应用'
      if (!data && !panel.hidden && !hits.length) showList()
      break
    case 'catalog': loadCatalog(data); break
    case 'icons':
      for (const [id,src] of Object.entries(data)) images.set(id,src)
      for (const node of document.querySelectorAll('.art')) {
        const id = node.dataset.id
        if (Object.hasOwn(data,id) && apps.has(id)) node.replaceWith(art(apps.get(id)))
      }
      break
    case 'toggle': panel.hidden ? openPanel() : dismiss(); break
    case 'options': openPanel(true); break
    case 'dismiss': dismiss(); break
    case 'notice': notice(data); break
  }
}

window.onresize = redraw
window.onblur = () => { if (prefs) dismiss() }
document.addEventListener('animationend',clip)
send('ready')
