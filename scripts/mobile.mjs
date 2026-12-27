// Only serve the offline preview. Never expose .env, data or the admin console.
import {createServer} from 'node:http'
import {networkInterfaces} from 'node:os'
import {readFileSync} from 'node:fs'
const page=readFileSync(new URL('../preview.html',import.meta.url))
const ip=Object.values(networkInterfaces()).flat().find(x=>x.family==='IPv4'&&!x.internal&&/^(192\.168\.|10\.|172\.(1[6-9]|2\d|3[01])\.)/.test(x.address))?.address
if(!ip)throw Error('未检测到局域网 IPv4 地址，请连接 Wi-Fi。')
const server=createServer((req,res)=>{
 if(req.url!=='/'||req.method!=='GET'){res.writeHead(404);res.end();return}
 res.writeHead(200,{'Content-Type':'text/html; charset=utf-8'})
 res.end(page)
})
const url='http://'+ip+':8091/'
server.on('error',err=>{
  console.error('无法启动预览：',err.message)
  if(err.code==='EADDRINUSE')console.error('端口已占用，请检查是否已启动预览。')
  if(['EPERM','EACCES'].includes(err.code))console.error('当前环境禁止监听，请在 Mac 的 Finder 中双击项目目录里的「手机预览.command」。')
  process.exitCode=1
})
server.listen(8091,ip,async()=>{
  try{
    const response=await fetch(url,{signal:AbortSignal.timeout(5000)})
    if(!response.ok || !page.equals(Buffer.from(await response.arrayBuffer())))throw Error('预览内容不匹配')
    console.log('本机自检通过。请用同一 Wi-Fi 下的手机访问：\n'+url)
  }catch(err){
    console.warn('服务已监听，但本机访问自检失败：',err.message,url)
  }
  console.log('仅在可信局域网中使用，按 Ctrl+C 停止。')
})
