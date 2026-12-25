chrome.runtime.onMessage.addListener((m,sender,sendResponse)=>{
 if(sender.id!==chrome.runtime.id||!m.ask)return
 sendResponse(confirm('Use the PC Remote phone mic for new audio requests on '+location.hostname+'? This tab can receive your phone audio. Switch mic or rejoin if your call has started. Click PC Remote again to stop.'))
})
chrome.runtime.onConnect.addListener(p=>{
 if(p.name!=='mic'||p.sender?.id!==chrome.runtime.id)return
 let ended=false
 const send=message=>window.postMessage({pcrAudio18:message},location.origin)
 function end(error){
  if(ended)return
  ended=true;send({end:true})
  if(error)alert('PC Remote • '+error)
 }
 p.onDisconnect.addListener(()=>end())
 p.onMessage.addListener(msg=>{
  if(msg.end)return end(msg.error)
  if(msg.ready)return send({ready:true})
  if(msg.PCM&&msg.PCM.length===2560)send({pcm:msg.PCM})
 })
})
