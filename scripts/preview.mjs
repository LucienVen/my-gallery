import {readFileSync,writeFileSync} from 'node:fs'
import assert from 'node:assert/strict'
import {fileURLToPath} from 'node:url'
process.chdir(fileURLToPath(new URL('../',import.meta.url)))
const read=path=>readFileSync('public/'+path,'utf8')
const data=JSON.parse(read('gallery.json'))
const ids=new Set(data.works.map(w=>w.id))
assert(ids.size && ids.size===data.works.length,'作品 id 为空或重复')
const assets=new Map()
for(const w of data.works){
  for(const prop of ['id','file','title','category','year'])assert(w[prop],prop+' 缺失')
  for(const prop of ['file','thumb']){
    if(!w[prop])continue
    const url=new URL(w[prop],new URL(data.base,new URL('../public/',import.meta.url)))
    if(url.protocol==='https:'){w[prop]=url.href;continue}
    assert(url.protocol==='file:' && url.href.startsWith(new URL('../public/',import.meta.url).href))
    const bytes=readFileSync(url)
    assert(bytes.length)
    assets.set(url.href,bytes.length)
    const ext=url.pathname.split('.').pop().toLowerCase().replace(/^jpg$/,'jpeg')
    w[prop]='data:image/'+ext+';base64,'+bytes.toString('base64')
  }
}
const js=read('gallery.js').split('// GALLERY_BOOT')[0]
const html=read('index.html').replace('<link rel="stylesheet" href="style.css">',()=>'<style>'+read('style.css')+'</style>')
  .replace('<script src="gallery.js" defer></script>','')
  .replace('</html>',()=>'<script>'+js+'\nstart('+JSON.stringify(data).replaceAll('<','\\u003c')+')</script></html>')
writeFileSync('preview.html',html)
console.log(data.works.length+' works, '+assets.size+' local images verified.')
