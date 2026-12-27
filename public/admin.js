const $=s=>document.querySelector(s)
const statusText=$('[role=status]'), save=$('#save')
let data,dirty=false,busy=false
function message(text){statusText.textContent=text}
function change(){
  dirty=true
  save.disabled=busy
  message('有未发布的修改')
}
window.onbeforeunload=e=>{if(dirty||busy){e.preventDefault();e.returnValue=true}}
function node(tag,text=''){
  const el=document.createElement(tag)
  el.textContent=text
  return el
}
function button(title,click,disabled=false){
  const b=node('button',title)
  b.onclick=click
  b.disabled=disabled
  return b
}
async function request(path,method,body){
  const res=await fetch(path,{method,body,headers:{'X-Gallery':'admin'}})
  if(!res.ok)throw new Error((await res.text()).slice(0,160))
  return res.json()
}
async function task(job){
  if(busy)return
  busy=true
  save.disabled=true
  $('main').inert=true
  try{await job()}catch(e){message(e.message)}
  finally{busy=false;save.disabled=!dirty;$('main').inert=false}
}
save.onclick=()=>task(async()=>{
  message('正在发布…')
  data.revision=await request('api/gallery','PUT',JSON.stringify(data))
  dirty=false
  message('已发布，刷新网站即可查看')
})
function options(select,value){
  select.replaceChildren(...data.categories.map(c=>new Option(c,c)))
  if(data.categories.includes(value))select.value=value
}
function swap(list,index,offset){
  const next=index+offset
  ;[list[index],list[next]]=[list[next],list[index]]
  change()
  draw()
}
function arrows(list,i){
  return [button('↑',()=>swap(list,i,-1),!i),button('↓',()=>swap(list,i,1),i===list.length-1)]
}
function check(name){
  if(!name||!name.trim())return false
  if(data.categories.includes(name.trim())){message('已有同名系列');return false}
  return true
}
$('form').onsubmit=e=>{
  e.preventDefault()
  const field=$('form input')
  if(!check(field.value))return
  data.categories.push(field.value.trim())
  field.value=''
  change();draw()
}
function draw(){
  const {categories,works}=data
  $('#layouts').replaceChildren()
  for(const [key,title] of Object.entries({archive:'摄影目录',book:'错落双栏',portfolio:'封面翻页',grid:'整齐网格',single:'单列长卷'})){
    const b=button(title,()=>{data.layout=key;change();draw()})
    b.classList.toggle('selected',data.layout===key)
    $('#layouts').append(b)
  }
  options($('#upload select'),$('#upload select').value)
  $('#upload button').disabled=!categories.length
  $('#cats').replaceChildren()
  categories.forEach((c,i)=>{
    const row=node('div'),group=works.filter(w=>w.category===c)
    row.append(node('span',c+' · '+group.length),...arrows(categories,i),button('改名',()=>{
      const name=prompt('系列名称',c)
      if(!check(name))return
      categories[i]=name.trim()
      group.forEach(w=>w.category=categories[i])
      change();draw()
    }),button('删除',()=>{
      if(group.length)return message('请先将这个系列的作品移到其他系列')
      if(confirm('删除系列「'+c+'」？')){categories.splice(i,1);change();draw()}
    }))
    $('#cats').append(row)
  })
  $('#works').replaceChildren()
  works.forEach((w,i)=>{
    const row=node('article'),img=new Image(),fields=node('div'),actions=node('div')
    img.loading='lazy'
    img.alt=w.title
    img.src=new URL(w.thumb||w.file,new URL(data.base,document.baseURI)).href
    fields.className='fields'
    actions.className='actions'
    for(const [key,title] of Object.entries({title:'作品名',year:'年份',place:'地点',category:'系列',note:'摄影手记（选填）'})){
      const field=node(key==='category'?'select':key==='note'?'textarea':'input')
      if(key==='category')options(field,w.category)
      if(key==='year')field.type='number'
      field.placeholder=title
      field.setAttribute('aria-label',title)
      field.value=w[key]??''
      if(key==='note')field.rows=3
      field.oninput=()=>{
        if(key==='category')delete w.cover
        w[key]=key==='year'?Number(field.value):field.value
        change()
        if(key==='category')draw()
      }
      fields.append(field)
    }
    const group=works.filter(item=>item.category===w.category)
    const isCover=(group.find(item=>item.cover)||group[0])===w
    actions.append(button(isCover?(w.cover?'系列封面':'默认封面'):'设为封面',()=>{
      group.forEach(item=>delete item.cover)
      w.cover=true
      change();draw()
    },!!w.cover),...arrows(works,i),button('移除',()=>{
      if(confirm('将「'+w.title+'」从展示中移除？')){works.splice(i,1);change();draw()}
    }))
    row.append(img,fields,actions)
    $('#works').append(row)
  })
}
function jpeg(img,size,quality){
  const scale=Math.min(1,size/Math.max(img.width,img.height))
  const canvas=node('canvas')
  canvas.width=Math.max(1,Math.round(img.width*scale))
  canvas.height=Math.max(1,Math.round(img.height*scale))
  const ctx=canvas.getContext('2d')
  ctx.fillStyle='white'
  ctx.fillRect(0,0,canvas.width,canvas.height)
  ctx.drawImage(img,0,0,canvas.width,canvas.height)
  return new Promise((resolve,reject)=>canvas.toBlob(blob=>blob?resolve(blob):reject(Error('照片转换失败')),'image/jpeg',quality))
}
const picker=$('[type=file]')
$('#upload button').onclick=()=>picker.click()
picker.onchange=()=>task(async()=>{
  const files=Array.from(picker.files),category=$('#upload select').value
  picker.value=''
  let i=0
  for(const file of files){
    message('正在上传 '+(++i)+' / '+files.length+'　'+file.name)
    const img=await createImageBitmap(file)
    const form=new FormData()
    try{
      form.append('file',await jpeg(img,2800,.92),'photo.jpg')
      form.append('thumb',await jpeg(img,1100,.86),'thumb.jpg')
    }finally{img.close()}
    const urls=await request('api/upload','POST',form)
    data.works.splice(i-1,0,{...urls,title:file.name.replace(/\.[^.]+$/,''),category,year:new Date().getFullYear(),place:''})
    change();draw()
  }
  message('已上传 '+i+' 张，保存并发布后前台可见')
})
request('gallery.json','GET').then(c=>{
  data=c
  for(const key of ['name','latin','about']){
    const field=$('#'+key)
    field.value=data[key]
    field.oninput=()=>{data[key]=field.value;change()}
  }
  draw()
  $('main').hidden=false
  message('共 '+data.works.length+' 张作品')
}).catch(e=>message(e.message))
