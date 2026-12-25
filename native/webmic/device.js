// This adapter is installed only by the user's toolbar click on a supported
// meeting tab. It does not read, capture or relay local microphone content.
;(()=>{
 if(window.__pcRemoteWebMic18)return
 const md=navigator.mediaDevices
 if(!md)return
 const original=['getUserMedia','enumerateDevices'].map(k=>[k,Object.getOwnPropertyDescriptor(md,k)])
 const oldGet=md.getUserMedia.bind(md),oldDevices=md.enumerateDevices.bind(md)
 let live=false,ctx,out,next=0
 const id='pc-remote-phone-mic'
 const tracks=new Set()
 const changed=()=>md.dispatchEvent(new Event('devicechange'))
 function off(){
  if(!live)return
  live=false
  for(const track of tracks)track.stop()
  tracks.clear()
  if(ctx)ctx.close().catch(()=>{})
  ctx=null;out=null;next=0
  for(const [k,d] of original){
   if(d)Object.defineProperty(md,k,d)
   else delete md[k]
  }
  changed()
 }
 async function open(c){
  if(!c?.audio||!live)return oldGet(c)
  const context=ctx
  if(context.state!=='running')await context.resume()
  const result=c.video?await oldGet({...c,audio:false}):new MediaStream()
  if(!live||context!==ctx){result.getTracks().forEach(t=>t.stop());throw new DOMException('Phone mic disconnected','NotReadableError')}
  const t=out.stream.getAudioTracks()[0].clone()
  tracks.add(t);result.addTrack(t)
  return result
 }
 function start(){
  if(live)off()
  ctx=new AudioContext({sampleRate:48000,latencyHint:'interactive'})
  out=ctx.createMediaStreamDestination()
  live=true
  md.enumerateDevices=async()=>[...await oldDevices(),{kind:'audioinput',deviceId:id,groupId:id,label:'PC Remote Web Mic',toJSON(){return {kind:this.kind,deviceId:id,groupId:id,label:this.label}}}]
  md.getUserMedia=open
  ctx.resume().catch(()=>{})
  changed()
 }
 function feed(v){
  if(!live||!ctx||ctx.state!=='running'||typeof v!=='string'||v.length!==2560)return
  for(const t of tracks)if(t.readyState==='ended')tracks.delete(t)
  if(!tracks.size)return
  const pcm=new Int16Array(Uint8Array.from(atob(v),a=>a.charCodeAt(0)).buffer)
  const buffer=ctx.createBuffer(1,pcm.length,48000),channel=buffer.getChannelData(0)
  for(let i=0;i<pcm.length;i++)channel[i]=pcm[i]/32768
  const node=ctx.createBufferSource()
  node.buffer=buffer;node.connect(out)
  if(next<ctx.currentTime)next=ctx.currentTime+.06
  if(next>ctx.currentTime+.24)return
  node.start(next);next+=buffer.duration
 }
 window.addEventListener('message',e=>{
  if(e.source!==window||e.origin!==location.origin)return
  const m=e.data?.pcrAudio18
  if(m?.end)off()
  else if(m?.ready)start()
  else if(m?.pcm)feed(m.pcm)
 })
 for(const ev of ['pointerdown','keydown'])window.addEventListener(ev,()=>{if(ctx?.state==='suspended')ctx.resume().catch(()=>{})},{capture:true})
 window.__pcRemoteWebMic18=true
})()
