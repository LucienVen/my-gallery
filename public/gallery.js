const $ = selector => document.querySelector(selector)
function el(tag,text='',cls=''){
  const node=document.createElement(tag)
  node.textContent=text
  node.className=cls
  return node
}
// Expand only the outer bands of the photograph into the surrounding margins.
function ambientLight(img){
  const layer=el('div','','ambient')
  layer.setAttribute('aria-hidden','true')
  document.body.prepend(layer)
  const sample=el('canvas')
  sample.width=sample.height=12
  const ctx=sample.getContext('2d',{willReadFrequently:true})
  let active=null
  function paint(){
    if(!active || !img.naturalWidth)return
    const box=img.getBoundingClientRect(), page=layer.getBoundingClientRect()
    const scale=Math.min(box.width/img.naturalWidth,box.height/img.naturalHeight)
    if(!scale || !page.width || !page.height)return
    // Account for letterboxing from object-fit: contain, including portrait photos.
    const width=img.naturalWidth*scale, height=img.naturalHeight*scale
    const x=box.left-page.left+(box.width-width)/2
    const y=box.top-page.top+(box.height-height)/2
    const out=active.getContext('2d')
    const reachX=Math.max(180,page.width*.32), reachY=Math.max(170,Math.min(320,innerHeight*.32))
    const xs=[x-reachX,x,x+width,x+width+reachX]
    const ys=[y-reachY,y,y+height,y+height+reachY]
    const src=[0,2,10,12]
    out.setTransform(active.width/page.width,0,0,active.height/page.height,0,0)
    out.clearRect(0,0,page.width,page.height)
    for(let i=0;i<3;i++)for(let j=0;j<3;j++){
      out.drawImage(sample,src[i],src[j],src[i+1]-src[i],src[j+1]-src[j],
        xs[i],ys[j],xs[i+1]-xs[i]+1,ys[j+1]-ys[j]+1)
    }
    out.globalCompositeOperation='destination-in'
    for(const [stops,horizontal] of [[xs,true],[ys,false]]){
      const [a,b,c,d]=stops
      const fade=horizontal?out.createLinearGradient(a,0,d,0):out.createLinearGradient(0,a,0,d)
      fade.addColorStop(0,'transparent')
      fade.addColorStop((b-a)/(d-a),'black')
      fade.addColorStop((c-a)/(d-a),'black')
      fade.addColorStop(1,'transparent')
      out.fillStyle=fade
      out.fillRect(0,0,page.width,page.height)
    }
    out.globalCompositeOperation='source-over'
  }
  img.onload=()=>{
    if(!ctx || !layer.isConnected)return
    sample.width=12
    ctx.imageSmoothingQuality='high'
    ctx.drawImage(img,0,0,12,12)
    const next=el('canvas')
    next.width=next.height=128
    try{
      // Bound both darkness and chroma, leaving near-neutral photos neutral.
      const pixels=ctx.getImageData(0,0,12,12), p=pixels.data
      for(let i=0;i<p.length;i+=4){
        const l=.213*p[i]+.715*p[i+1]+.072*p[i+2]
        for(let k=i;k<i+3;k++)p[k]=Math.min(255,222+.088*l+Math.max(-15,Math.min(15,(p[k]-l)*.36)))
      }
      ctx.putImageData(pixels,0,0)
    }catch(e){
      // A cross-origin OSS image can still be drawn without reading its pixels.
      if(e.name!=='SecurityError')throw e
      next.className='unreadable'
    }
    layer.firstChild?.removeAttribute('data-visible')
    while(layer.children.length>1)layer.lastChild.remove()
    active=next
    layer.prepend(next)
    paint()
    requestAnimationFrame(()=>{if(active===next)next.dataset.visible=''})
  }
  img.onerror=()=>{active=null;layer.replaceChildren()}
  const observer=new ResizeObserver(paint)
  observer.observe(img)
  observer.observe(layer)
  return ()=>{
    observer.disconnect()
    img.onload=img.onerror=null
    layer.remove()
    active=null
  }
}

// 新旧清单共用既有排版和切图逻辑。精选只影响导航。
function visitorData(data){
  if(data.schemaVersion===undefined)return data
  if(data.schemaVersion!==2)throw Error('不支持的清单版本')
  const featured=new Set(data.featuredSeriesIds)
  return {...data.site,base:'./',categories:data.series.map(s=>s.name),
    featured:data.series.filter(s=>featured.has(s.id)).map(s=>s.name),
    notes:data.series.map(s=>s.note),
    works:data.series.flatMap(s=>s.photos.map(p=>({...p,title:p.title||'',file:p.display,category:s.name,cover:p.id===s.coverId})))}
}
// 灯箱独立处理触摸。以完整构图为 1 倍，平移边界按照片实际尺寸计算。
function touchViewer(dialog,step){
  const img=dialog.querySelector('img')
  const mobile=matchMedia('(pointer:coarse), (max-width:700px)')
  const full=dialog.querySelector('#expand')
  let scale=1,x=0,y=0,gesture,lastTap,tapTimer,hideTimer,ownsFull=false
  function controls(show){
    clearTimeout(hideTimer)
    dialog.classList.toggle('quiet',!show)
    if(show&&mobile.matches)hideTimer=setTimeout(()=>controls(false),3000)
  }
  function reset(){
    clearTimeout(tapTimer)
    lastTap=gesture=null
    scale=1
    x=y=0
    img.style.transform=''
    img.classList.remove('settle')
    controls(true)
  }
  // 把手指下方的像素固定在手势中心，同时允许双指整体平移。
  function zoom(g,cx,cy,value){
    const w=img.clientWidth,h=img.clientHeight
    if(!img.naturalWidth||!w||!h)return
    scale=Math.min(5,Math.max(1,value))
    const fit=Math.min(w/img.naturalWidth,h/img.naturalHeight)
    const limit=(offset,span)=>Math.sign(offset)*Math.min(Math.abs(offset),Math.max(0,span/2))
    x=limit(cx-w/2-(g.cx-w/2-g.x)*scale/g.scale,img.naturalWidth*fit*scale-w)
    y=limit(cy-h/2-(g.cy-h/2-g.y)*scale/g.scale,img.naturalHeight*fit*scale-h)
    img.style.transform='translate3d('+x+'px,'+y+'px,0) scale('+scale+')'
  }
  function point(touches){
    const [a,b=a]=touches
    return {cx:(a.clientX+b.clientX)/2,cy:(a.clientY+b.clientY)/2,d:Math.hypot(a.clientX-b.clientX,a.clientY-b.clientY)}
  }
  function begin(touches,multi){
    gesture={...point(touches),x,y,scale,multi,moved:false}
    img.classList.remove('settle')
    if(multi){
      clearTimeout(tapTimer)
      lastTap=null
      controls(false)
    }
  }
  img.ontouchstart=e=>{
    if(mobile.matches)begin(e.touches,e.touches.length>1)
  }
  img.ontouchmove=e=>{
    if(!gesture)return
    const {cx,cy,d}=point(e.touches),g=gesture
    if(Math.hypot(cx-g.cx,cy-g.cy)>8)g.moved=true
    if(d||g.scale>1){
      controls(false)
      zoom(g,cx,cy,d?g.scale*d/Math.max(1,g.d):g.scale)
    }
  }
  img.ontouchcancel=()=>{gesture=null}
  img.ontouchend=e=>{
    if(!gesture)return
    const g=gesture
    gesture=null
    if(e.touches.length){begin(e.touches,true);return}
    if(g.multi)return
    const {clientX:cx,clientY:cy}=e.changedTouches[0]
    const dx=cx-g.cx,dy=cy-g.cy
    if(g.moved||Math.hypot(dx,dy)>8){
      if(scale===1&&Math.abs(dx)>55&&Math.abs(dx)>Math.abs(dy))step(dx<0?1:-1)
      return
    }
    clearTimeout(tapTimer)
    if(lastTap&&Math.hypot(cx-lastTap.cx,cy-lastTap.cy)<36){
      lastTap=null
      img.classList.add('settle')
      zoom(g,cx,cy,scale>1?1:2.5)
      controls(scale===1)
    }else{
      lastTap={cx,cy}
      tapTimer=setTimeout(()=>{
        lastTap=null
        controls(dialog.classList.contains('quiet'))
      },280)
    }
  }
  // dialog 不能直接请求全屏，使用文档根节点；不支持时保留视口灯箱。
  if(full&&document.fullscreenEnabled){
    full.hidden=false
    full.onclick=async()=>{
      try{
        if(document.fullscreenElement)await document.exitFullscreen()
        else{
          await document.documentElement.requestFullscreen()
          ownsFull=true
        }
      }catch{full.hidden=true}
    }
    document.addEventListener('fullscreenchange',()=>{
      const active=!!document.fullscreenElement
      if(!active)ownsFull=false
      full.setAttribute('aria-label',active?'退出全屏':'全屏查看')
      full.classList.toggle('active',active)
    })
  }
  dialog.onclose=()=>{
    reset()
    clearTimeout(hideTimer)
    if(ownsFull&&document.fullscreenElement)document.exitFullscreen().catch(()=>{})
  }
  window.addEventListener('resize',()=>{if(dialog.open)reset()})
  return reset
}

function start(input){
  const data=visitorData(input)
  const {works,base,name,latin,layout,categories}=data
  const main=$('main'), dialog=$('dialog')
  const source=(w,key)=>new URL(w[key]||w.file,new URL(base,document.baseURI)).href
  document.title=name+' — '+latin
  $('strong').textContent=name
  $('small').textContent=latin
  $('footer').textContent='© '+new Date().getFullYear()+' '+latin
  const groups=new Map(categories.map(c=>[c,works.filter(w=>w.category===c)]).filter(([,list])=>list.length))
  const covers=Array.from(groups.values(),list=>list.find(w=>w.cover)||list[0])
  const route=c=>'#works/'+encodeURIComponent(c)
  const number=n=>String(n).padStart(2,'0')
  const dimensions=new Map()
  let homeScroll=0
  history.scrollRestoration='manual'
  let photos=[],current=0
  function show(index){
    if(index!==current)turn(index)
    if(!dialog.open){dialog.showModal();resetViewer()}
  }
  $('#close').onclick=()=>dialog.close()
  $('#prev').onclick=()=>turn(current-1)
  $('#next').onclick=()=>turn(current+1)
  function swipe(target){
    let x,y
    target.ontouchstart=e=>{x=e.touches[0].clientX;y=e.touches[0].clientY}
    target.ontouchend=e=>{
      const dx=e.changedTouches[0].clientX-x
      if(Math.abs(dx)>55 && Math.abs(dx)>Math.abs(e.changedTouches[0].clientY-y))turn(current+(dx<0?1:-1))
    }
  }
  const resetViewer=touchViewer(dialog,delta=>turn(current+delta))
  let turn,clearLight
  function portfolio(series){
    const stage=el('button','','stage'), img=new Image()
    stage.append(img)
    if(series && window.ResizeObserver)clearLight=ambientLight(img)
    const bar=el('div','','pager'),caption=el('h1'),count=el('span')
    const left=el('button','←'),right=el('button','→')
    left.setAttribute('aria-label','上一张')
    right.setAttribute('aria-label','下一张')
    caption.setAttribute('aria-live','polite')
    bar.append(caption)
    if(series&&story(series).length){
      const link=el('button','系列手记 ↗','readLink')
      link.onclick=()=>readNote(series)
      bar.append(link)
    }
    if(photos.length>1)bar.append(left,count,right)
    const note=el('p','','note'),strip=el('div','','strip')
    const info=el('div','','info')
    info.append(bar,note)
    main.append(stage,info)
    if(series){
      strip.setAttribute('role','group')
      strip.setAttribute('aria-label','系列缩略图')
      photos.forEach((w,i)=>{
        const b=el('button'),thumb=new Image()
        thumb.alt=w.title
        thumb.loading='lazy'
        thumb.src=source(w,'thumb')
        b.append(thumb)
        b.onclick=()=>turn(i)
        strip.append(b)
      })
      info.append(strip)
    }
    turn=n=>{
      if(dialog.open)resetViewer()
      current=(n+photos.length)%photos.length
      const w=photos[current]
      img.src=source(w,'file')
      img.alt=w.title
      caption.replaceChildren(series?w.title:w.category,el('time',series?[w.place,w.year].filter(Boolean).join('　·　'):number(groups.get(w.category).length)+' 张'))
      count.textContent=number(current+1)+'  /  '+number(photos.length)
      note.textContent=series?w.note||'':''
      if(!series)return
      strip.querySelector('[aria-current]')?.removeAttribute('aria-current')
      const selected=strip.children[current]
      selected.setAttribute('aria-current','true')
      strip.scrollLeft=selected.offsetLeft-(strip.clientWidth-selected.offsetWidth)/2
      $('dialog img').src=img.src
      $('dialog img').alt=w.title
      $('dialog p').textContent=[w.title,w.place,w.year].filter(Boolean).join('　·　')
      $('#prev').hidden=$('#next').hidden=photos.length<2
    }
    left.onclick=()=>turn(current-1)
    right.onclick=()=>turn(current+1)
    swipe(stage)
    stage.onclick=()=>{
      if(series)show(current)
      else location.hash=route(photos[current].category)
    }
    document.onkeydown=e=>{
      if(e.altKey||e.ctrlKey||e.metaKey)return
      if(e.key==='ArrowLeft'||e.key==='ArrowRight'){
        e.preventDefault()
        turn(current+(e.key==='ArrowLeft'?-1:1))
      }
    }
    // 旧清单维持封面优先，V2 始终从第一张可见照片开始。
    const initial=series&&!data.featured?photos.indexOf(covers.find(w=>w.category===series)):0
    turn(initial)
  }
  const story=c=>{
    const text=data.notes?.[categories.indexOf(c)]?.trim()
    return text?text.split(/\n{2,}/):[]
  }
  function period(c){
    const years=groups.get(c).map(w=>w.year)
    return [...new Set([Math.min(...years),Math.max(...years)])].join(' — ')
  }
  const reader=el('dialog','','reader')
  reader.setAttribute('aria-label','系列摄影手记')
  document.body.append(reader)
  reader.onclick=e=>{if(e.target===reader)reader.close()}
  reader.onkeydown=e=>e.stopPropagation()
  function readNote(c){
    const content=el('article'),close=el('button','×','dismiss')
    close.setAttribute('aria-label','关闭系列手记')
    close.onclick=()=>reader.close()
    const head=el('h2',c)

    content.append(el('div','系列手记　 /　 FIELD NOTES','eyebrow'),head,el('div',period(c)+'　 ·　 '+number(groups.get(c).length)+' 张作品','period'))
    for(const t of story(c))content.append(el('p',t))
    reader.replaceChildren(close,content)
    reader.showModal()
    reader.scrollTop=0
  }
  function excerpt(c,place){
    const box=el('div','','essay '+place),lines=story(c)
    if(!lines.length)return box
    const prose=el('div','','prose')
    for(const t of lines)prose.append(el('p',t))
    box.append(prose)
    if(lines.length>1||lines[0].length>48||lines[0].includes('\n')){
      const toggle=el('button','阅读全文 ↗','readLink')
      toggle.onclick=()=>readNote(c)
      box.append(toggle)
    }
    return box
  }

  let chosen='',listScroll=0,fitObserver
  function navigation(directory,category){
    fitObserver?.disconnect()
    const box=$('#categories')
    box.replaceChildren()
    if(directory)return
    const shortcuts=el('div','','shortcuts')
    box.append(shortcuts)
    for(const c of data.featured){
      if(!groups.has(c))continue
      const a=el('a',c,category===c?'active':'')
      a.href=route(c)
      a.title=c
      shortcuts.append(a)
    }
    const all=el('a','全部系列','allLink')
    all.href='#directory'
    box.append(all)
    function fit(){
      if(!box.isConnected||!box.contains(shortcuts))return
      const horizontal=getComputedStyle(box).flexDirection==='row'
      const nodes=Array.from(shortcuts.children)
      nodes.forEach(a=>a.hidden=false)
      if(horizontal){
        for(let j=nodes.length-1;j>=0&&shortcuts.scrollWidth>shortcuts.clientWidth+1;j--)nodes[j].hidden=true
      }
      shortcuts.classList.toggle('none',!nodes.length)
    }
    fit()
    if(window.ResizeObserver){fitObserver=new ResizeObserver(fit);fitObserver.observe(box)}
  }
  function directoryPage(){
    if(!groups.has(chosen))chosen=categories.find(c=>groups.has(c))
    const back=el('a','← Works','return')
    back.href='#works'
    const heading=el('div','','dirHead')
    heading.append(el('h1','全部系列'),el('span',number(groups.size)),back)
    const left=el('section','','dirLeft'),names=el('div','','dirNames')
    left.append(heading,names)
    main.append(left)
    if(!chosen){main.append(el('p','暂无已发布系列'));return}
    const card=el('a','','dirCover'),photo=new Image(),text=el('div','','dirCaption')
    card.append(photo,text)
    const right=el('div','','dirPageRight')
    right.append(card);main.append(right)
    function choose(c){
      chosen=c
      if(right.isConnected)right.replaceChildren(card,excerpt(c,'dirNote'))
      const list=groups.get(c),cover=list.find(w=>w.cover)||list[0]
      const ys=list.map(w=>w.year).filter(Boolean)
      const year=ys.length?[...new Set([Math.min(...ys),Math.max(...ys)])].join('–'):''
      for(const b of names.children)b.setAttribute('aria-pressed',String(b.dataset.name===c))
      card.href=route(c)
      photo.alt=c+' · 系列封面'
      photo.src=source(cover,'file')
      text.replaceChildren(el('span',c),el('small',[year,list.length+' 张'].filter(Boolean).join('　·　')),el('span','进入系列 →'))
    }
    for(const [c,list] of groups){
      const b=el('button')
      b.dataset.name=c
      b.append(el('span',c),el('time',Math.max(...list.map(p=>p.year))||''))
      b.onclick=()=>choose(c)
      b.onkeydown=e=>{
        if(!['ArrowUp','ArrowDown'].includes(e.key))return
        e.preventDefault()
        const next=e.key==='ArrowUp'?b.previousElementSibling:b.nextElementSibling
        if(next){next.focus();next.click()}
      }
      names.append(b)
    }
    choose(chosen)
    names.scrollTop=listScroll;if(!listScroll){const b=names.querySelector('[aria-pressed=true]');if(b&&b.offsetTop>names.clientHeight)names.scrollTop=b.offsetTop-names.clientHeight/2}
    names.onscroll=()=>{listScroll=names.scrollTop}
  }

  function render(){
    if(reader.open)reader.close()
    clearLight?.()
    clearLight=null
    document.onkeydown=null
    if(dialog.open)dialog.close()
    const about=location.hash==='#about'
    const category=categories.find(c=>groups.has(c)&&location.hash===route(c))
    const directory=!!data.featured&&location.hash==='#directory'
    document.body.classList.toggle('browsing',directory)
    const mode=directory?'directory':about?'about':category?'portfolio':layout
    document.body.classList.toggle('folio',mode==='portfolio')
    const archive=mode==='archive'
    document.body.classList.toggle('catalog',archive)
    $('nav>a').classList.toggle('active',archive)
    main.className=mode
    main.replaceChildren()
    $('#categories').replaceChildren()
    if(data.featured){
      navigation(directory,category)
      if(directory)return directoryPage()
    }else{
      for(const c of ['',...groups.keys()]){
        if(archive&&!c)continue
        const a=el('a',c||'全部系列',!about&&(category||'')===c?'active':'')
        a.href=c?route(c):'#works'
        $('#categories').append(a)
      }
    }
    $('a[href="#about"]').className=about?'active':''
    if(about){
      const image=new Image()
      if(works.length){
        image.src=source(works[0],'file')
        image.alt=works[0].title
        main.append(image)
      }
      main.append(el('p',data.about))
      return
    }
    photos=category?groups.get(category):covers
    if(!photos.length){main.append(el('p','暂无作品'));return}
    if(mode==='portfolio')return portfolio(category)
    const cols=[el('div','','column'),el('div','','column')]
    if(layout==='book')main.append(...cols)
    photos.forEach((w,i)=>{
      const button=el('a','','card')
      button.style.order=i
      const img=new Image()
      img.alt=''
      if(dimensions.has(w))Object.assign(img,dimensions.get(w))
      img.onload=()=>dimensions.set(w,{width:img.naturalWidth,height:img.naturalHeight})
      if(i>1)img.loading='lazy'
      img.src=source(w,archive?'file':'thumb')
      button.href=route(w.category)
      const label=el('span','','label')
      if(archive){
        const years=groups.get(w.category).map(photo=>photo.year)
        const first=Math.min(...years),last=Math.max(...years)
        label.append(w.category,el('small',first===last?first:first+'–'+last))
      }else{
        label.append(el('i',number(i+1)),w.category,el('small',number(groups.get(w.category).length)+' 张'))
      }
      button.append(img,label)
      const parent=layout==='book'?cols[i%2]:main
      parent.append(button)
    })
  }
  window.onhashchange=e=>{
    const isHome=url=>['','#works'].includes(new URL(url).hash)
    if(isHome(e.oldURL))homeScroll=scrollY
    render()
    scrollTo(0,isHome(e.newURL)?homeScroll:0)
  }
  render()
}
// GALLERY_BOOT
// 后台使用同源 iframe 传入预览，不把草稿写到公开文件或 URL。
if(window.parent!==window&&location.search==='?draft-preview'){
  window.addEventListener('message',e=>{
    if(e.origin===location.origin&&e.source===window.parent&&e.data?.type==='gallery-preview')start(e.data.manifest)
  },{once:true})
}else fetch('gallery.json',{cache:'no-cache'}).then(r=>r.json()).then(start).catch(error=>{
  console.error(error)
  $('main').textContent='作品加载失败，请稍后重试。'
})
