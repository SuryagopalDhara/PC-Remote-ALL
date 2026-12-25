// A tab must be explicitly approved on each use. No microphone, webRequest,
// tab history or all-sites permissions. Native messaging exits on navigation.
let active,asking=false
const badge=(tabId,text)=>chrome.action.setBadgeText({tabId,text}).catch(()=>{})
function stop(item,error=''){
 if(!item||item!==active)return
 active=null
 item.native?.disconnect()
 try{item.channel.postMessage({end:true,error})}catch{}
 item.channel.disconnect()
 badge(item.id,'')
}
async function toggleMic(tab){
 if(asking)return
 const id=tab.id
 if(active){const same=active.id===id;stop(active);if(same)return}
 asking=true
 try{
  const u=new URL(tab.url)
  const allowed=u.protocol==='https:'&&(u.hostname==='meet.google.com'||((u.hostname==='zoom.us'||u.hostname.endsWith('.zoom.us'))&&u.pathname.startsWith('/wc/')))
  if(!allowed)throw Error('Unsupported tab')
  if(!await chrome.tabs.sendMessage(id,{ask:true},{frameId:0}))return
  await chrome.scripting.executeScript({target:{tabId:id,frameIds:[0]},world:'MAIN',files:['device.js']})
  const channel=chrome.tabs.connect(id,{name:'mic',frameId:0})
  const item={id,channel};active=item
  channel.onDisconnect.addListener(()=>{
   if(active===item){active=null;item.native?.disconnect();badge(id,'')}
  })
  const native=chrome.runtime.connectNative('in.sursite.pcremote')
  item.native=native
  native.onDisconnect.addListener(()=>{const reason=chrome.runtime.lastError?.message;stop(item,reason||'Phone mic disconnected.')})
  native.onMessage.addListener(data=>{
   if(active!==item)return
   if(data.error)return stop(item,data.error)
   if(data.ready)badge(id,'ON')
   channel.postMessage(data)
  })
  native.postMessage('start')
 }catch(e){if(active?.id===id)stop(active);badge(id,'!')}finally{asking=false}
}
chrome.action.onClicked.addListener(toggleMic)
