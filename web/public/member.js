import { memberSetup } from './pwa-state.js'
const byId=id=>document.getElementById(id)
const ios=/iPad|iPhone|iPod/.test(navigator.userAgent)||(navigator.platform==='MacIntel'&&navigator.maxTouchPoints>1)
const installed=()=>matchMedia('(display-mode: standalone)').matches||navigator.standalone===true
const supported=()=>isSecureContext&&'serviceWorker'in navigator&&'PushManager'in window&&'Notification'in window
let deferredInstall,registration,config,subscribed=false,busy=false,feedGeneration=0,setupGeneration=0,feedTimer,checking=true,bootPromise,verificationFailed=false,subscriptionMissing=false
let selectedClanIds=[], savedClanIds=null
const clanInputs=new Map()
const receivedAnnouncementIds=new Set()
const clanStorageKey='imperio-notification-clans'
const setupMessages={
 'AV-CONFIG':'Não foi possível carregar a configuração dos avisos. Verifique a conexão e tente novamente.',
 'AV-WORKER':'O navegador não conseguiu preparar os avisos. Abra pelo ícone do Império no iPhone ou pelo Chrome no Android e tente novamente.',
 'AV-PERMISSAO':'Permita os avisos quando o navegador perguntar ou confira a permissão nas configurações do aparelho.',
 'AV-INSCRICAO':'O navegador não conseguiu conectar os avisos deste aparelho. Verifique a conexão e tente novamente.',
 'AV-VERIFICAR':'Não foi possível verificar a inscrição com o servidor. Tente novamente.',
 'AV-SALVAR':'Não foi possível salvar a inscrição no servidor. Tente novamente.',
}
let installationObserved=false
const permission=()=>('Notification'in window?Notification.permission:'default')
window.addEventListener('beforeinstallprompt',event=>{event.preventDefault();deferredInstall=event;render()})
window.addEventListener('appinstalled',()=>{installationObserved=true;deferredInstall=null;return resumeSetup()})
async function request(path,options={}){
 const response=await fetch(path,{credentials:'omit',cache:'no-store',...options,headers:{'Content-Type':'application/json','X-Clanboard-Request':'1'}})
 const result=await response.json().catch(()=>({}))
 if(!response.ok)throw Error(result.error||'Não foi possível conectar. Verifique sua internet e tente novamente.')
 return result
}
function step(text){const li=document.createElement('li');li.textContent=text;return li}
function showSetupFailure(code){byId('action-feedback').textContent=`${setupMessages[code]} (${code})`}
function validClanIds(ids){
 return Array.isArray(ids)?config.clans.map(clan=>clan.id).filter(id=>ids.includes(id)):[]
}
function rememberedClans(){
 try{return validClanIds(JSON.parse(localStorage.getItem(clanStorageKey)))}catch{return []}
}
function clanSelectionChanged(){
 return selectedClanIds.join(',')!==savedClanIds?.join(',')
}
function acceptClanSelection(ids,preserveDraft=false){
 const preserve=preserveDraft&&savedClanIds&&clanSelectionChanged()
 savedClanIds=validClanIds(ids)
 if(!preserve)selectedClanIds=savedClanIds
 try{localStorage.setItem(clanStorageKey,JSON.stringify(savedClanIds))}catch{}
}
function prepareClanChoices(){
 if(!clanInputs.size){
  selectedClanIds=rememberedClans()
  if(!selectedClanIds.length)selectedClanIds=config.clans.map(clan=>clan.id)
 }
 clanInputs.clear()
 const options=config.clans.map(clan=>{
  const label=document.createElement('label'),input=document.createElement('input'),name=document.createElement('span')
  input.type='checkbox';input.value=clan.id;name.textContent=clan.name
  input.addEventListener('change',()=>{
   selectedClanIds=[...clanInputs.values()].filter(option=>option.checked).map(option=>option.value)
   renderClanChoices()
  })
  clanInputs.set(clan.id,input);label.append(input,name);return label
 })
 byId('clan-options').replaceChildren(...options)
}
function renderClanChoices(){
 byId('clan-preferences').hidden=!clanInputs.size
 for(const [id,input] of clanInputs){input.checked=selectedClanIds.includes(id);input.disabled=busy}
 byId('save-clans').hidden=!subscribed||permission()!=='granted'
 byId('save-clans').disabled=busy||!selectedClanIds.length||!clanSelectionChanged()
 byId('clan-selection-required').hidden=selectedClanIds.length>0
 byId('enable-notifications').disabled=busy||!registration||!selectedClanIds.length
}
function render(){
 const state=memberSetup({ios,installed:installed(),supported:supported(),permission:permission(),subscribed,verificationFailed,subscriptionMissing})
 document.body.classList.toggle('is-ready',state==='ready')
 for(const id of ['enable-notifications','install-app','install-instructions','retry-setup','test-notification','open-app'])byId(id).hidden=true
 byId('setup-status').className='setup-status'
 byId('member-feed').hidden=document.body.dataset.page!=='member'
 renderClanChoices()
 if(checking){byId('setup-status').textContent='Verificando os avisos deste celular…';byId('setup-description').textContent='Conferindo a permissão e a conexão dos avisos.';return}
 if(state==='install-first'){
  byId('setup-status').textContent='No iPhone, instale primeiro.'
  byId('setup-description').textContent='Os avisos exigem iOS ou iPadOS 16.4 ou superior. Abra pelo ícone do Império, escolha seus clãs e ative os avisos.'
  byId('install-instructions').hidden=false
  byId('install-steps').replaceChildren(...['Abra este link no Safari.','Toque em Compartilhar e em Adicionar à Tela de Início.','Se aparecer, ative Abrir como App da Web. Depois, toque em Adicionar, abra o Império pelo ícone e ative os avisos.'].map(step))
 }else if(state==='unsupported'){
  byId('setup-status').textContent='Abra no navegador do celular.';byId('setup-status').classList.add('warning')
  byId('setup-description').textContent='Se estiver no WhatsApp, abra este link no Chrome (Android) ou Safari (iPhone). É preciso um navegador com suporte a notificações e conexão segura.'
  byId('retry-setup').hidden=false
 }else if(state==='blocked'){
  byId('setup-status').textContent='Seus avisos estão bloqueados.';byId('setup-status').classList.add('warning')
  byId('setup-description').textContent='Permita as notificações nas configurações deste site ou app no celular. Depois, volte aqui e toque em Verificar novamente.';byId('retry-setup').hidden=false
 }else if(!config){
  byId('setup-status').textContent='Conecte-se para preparar o app.';byId('setup-description').textContent='Precisamos de internet para ativar os avisos.';byId('retry-setup').hidden=false
 }else if(!registration){
  byId('setup-status').textContent='Preparação dos avisos pendente.'
  byId('setup-description').textContent='Toque em Verificar novamente para preparar os avisos neste aparelho.'
  byId('retry-setup').hidden=false
 }else if(state==='retry'){
  byId('setup-status').textContent='Permissão ativa. Verificação pendente.'
  byId('setup-description').textContent='Não conseguimos confirmar a conexão com os avisos agora. Verifique sua internet e toque em Verificar novamente.'
  byId('retry-setup').hidden=false
 }else if(state==='enable'||state==='reconnect'){
  byId('setup-status').textContent=state==='reconnect'?'Reconecte os avisos deste celular.':'Ative os avisos dos seus clãs.'
  byId('setup-description').textContent=state==='reconnect'?'A permissão continua ativa. Toque abaixo para recuperar a conexão com os avisos.':'Marque todos os clãs em que você tem conta e ative os avisos.'
  byId('enable-notifications').hidden=false
  byId('enable-notifications').textContent=busy?'Conectando avisos…':state==='reconnect'?'Reconectar avisos':'Ativar avisos'
 }else{
  byId('setup-status').classList.add('ready');byId('setup-status').textContent='Avisos ativados.'
  byId('test-notification').hidden=false
  if(state==='install'){
   byId('setup-description').textContent='Agora instale o Império para acessar pelo ícone na tela inicial.'
   if(deferredInstall){byId('install-app').hidden=false;byId('install-app').disabled=busy}
   else{byId('install-instructions').hidden=false;byId('install-steps').replaceChildren(...['Abra o menu do navegador.','Escolha Instalar app ou Adicionar à tela inicial.','Se a opção ainda não aparecer, permaneça nesta página por alguns instantes e tente novamente.'].map(step))}
  }else{
   byId('setup-description').textContent='Você receberá avisos dos clãs marcados. Você pode alterar sua seleção a qualquer momento.'
   if(document.body.dataset.page==='install'){byId('open-app').hidden=false;byId('open-app').href='/app'}
  }
 }

}
function appKey(){return Uint8Array.from(atob(config.publicKey.replace(/-/g,'+').replace(/_/g,'/')),c=>c.charCodeAt(0))}
async function saveSubscription(subscription,clanIds){
 return request('/api/push/subscription',{method:'POST',body:JSON.stringify({subscription:subscription.toJSON(),clanIds,installed:installed()||installationObserved})})
}
async function restoreSubscription(subscription){
 return request('/api/push/subscription/restore',{method:'POST',body:JSON.stringify({subscription:subscription.toJSON(),installed:installed()||installationObserved})})
}
async function sync(){
 if(busy)return
 const current=++setupGeneration
 if(!config||!registration||!supported()||permission()!=='granted'){subscribed=false;verificationFailed=false;subscriptionMissing=false;checking=false;render();loadFeed();return}
 checking=true;busy=true;verificationFailed=false;subscriptionMissing=false;byId('action-feedback').textContent='';render()
 let stage='AV-INSCRICAO'
 try{
  let subscription=await registration.pushManager.getSubscription()
  if(permission()!=='granted'){subscribed=false}
  else{
   // Permission belongs to the browser. Repair a missing subscription only when
   // it is still granted; never request permission automatically on reopening.
   let prefs
   if(subscription){stage='AV-VERIFICAR';prefs=await restoreSubscription(subscription)}
   if(!subscription){subscriptionMissing=true;subscribed=false;subscription=await registration.pushManager.subscribe({userVisibleOnly:true,applicationServerKey:appKey()});subscriptionMissing=false}
   if(!prefs?.clanIds?.length){stage='AV-SALVAR';prefs=await saveSubscription(subscription,savedClanIds||selectedClanIds)}
   if(current===setupGeneration){
    subscribed=permission()==='granted'
    if(subscribed)acceptClanSelection(prefs.clanIds,true)
   }
  }
 }
 catch{if(current===setupGeneration){verificationFailed=true;showSetupFailure(stage)}}
 finally{busy=false;checking=false}
 if(current!==setupGeneration)return
 render();loadFeed()
}
byId('enable-notifications').addEventListener('click',async()=>{
 if(busy||!registration||!config||!selectedClanIds.length)return
 busy=true;verificationFailed=false;byId('action-feedback').textContent='';render()
 let stage='AV-PERMISSAO'
 try{
  // Ask directly from the tap, before any network call (required on iOS).
  const result=permission()==='granted'?'granted':await Notification.requestPermission()
  if(result!=='granted'){showSetupFailure(stage);return}
  stage='AV-INSCRICAO'
  let subscription=await registration.pushManager.getSubscription()
  if(!subscription){subscriptionMissing=true;subscription=await registration.pushManager.subscribe({userVisibleOnly:true,applicationServerKey:appKey()})}
  subscriptionMissing=false
  stage='AV-SALVAR'
  const prefs=await saveSubscription(subscription,selectedClanIds)
  acceptClanSelection(prefs.clanIds);subscribed=true
 }catch{verificationFailed=permission()==='granted';showSetupFailure(stage)}
 finally{busy=false;render();loadFeed()}
})
byId('save-clans').addEventListener('click',async()=>{
 if(busy||!subscribed||!selectedClanIds.length||!clanSelectionChanged())return
 busy=true;byId('action-feedback').textContent='';render()
 try{
  const subscription=await registration.pushManager.getSubscription()
  if(!subscription)throw Error('Verifique novamente a ativação dos avisos antes de salvar.')
  const prefs=await saveSubscription(subscription,selectedClanIds)
  acceptClanSelection(prefs.clanIds)
  receivedAnnouncementIds.clear()
  byId('action-feedback').textContent='Clãs salvos neste aparelho.'
  loadFeed()
 }catch(e){byId('action-feedback').textContent=e.message}
 finally{busy=false;render()}
})
byId('install-app').addEventListener('click',async()=>{
 if(!subscribed||permission()!=='granted'){render();return}
 if(!deferredInstall)return
 const prompt=deferredInstall;deferredInstall=null
 try{await prompt.prompt();const choice=await prompt.userChoice;byId('action-feedback').textContent=choice.outcome==='accepted'?'Instalação solicitada. Procure o ícone do Império na tela inicial.':'Você pode instalar quando quiser. Os avisos precisam continuar ativados.'}catch{byId('action-feedback').textContent='Use a opção Instalar app no menu do navegador.'}
 render()
})
byId('retry-setup').addEventListener('click',()=>boot())
byId('test-notification').addEventListener('click',async()=>{
 const button=byId('test-notification');button.disabled=true;byId('action-feedback').textContent='Enviando um teste só para este celular…'
 try{
  const subscription=await registration.pushManager.getSubscription()
  if(!subscription)throw Error('Verifique novamente a ativação dos avisos antes de testar.')
  await request('/api/push/test',{method:'POST',body:JSON.stringify({subscription:subscription.toJSON()})})
  byId('action-feedback').textContent='Teste aceito pelo serviço de push. Confira a barra de notificações. Se não aparecer, confira os avisos do app e do navegador nas configurações do celular.'
 }catch(e){byId('action-feedback').textContent=e.message}
 finally{button.disabled=false}
})
async function loadFeed(){
 if(document.body.dataset.page!=='member')return
 const generation=++feedGeneration
 byId('feed-status').textContent='Buscando avisos…'
 try{
  const data=await request('/api/push/announcements')
  if(generation!==feedGeneration)return
  const linkedId=location.hash.slice(1)
  const items=data.items.filter(item=>item.id===linkedId||receivedAnnouncementIds.has(item.id)||!savedClanIds?.length||savedClanIds.includes(item.clanId))
  const cards=items.map(item=>{const card=document.createElement('article');card.className='feed-card';card.id=item.id;const time=document.createElement('time');time.dateTime=new Date(item.createdAt*1000).toISOString();time.textContent=new Date(item.createdAt*1000).toLocaleString('pt-BR');const clan=document.createElement('small');clan.className='feed-clan';clan.textContent=item.clanName||'Comunidade do Império';const title=document.createElement('h3');title.textContent=item.title;const p=document.createElement('p');p.textContent=item.body;card.append(time,clan,title,p);return card})
  byId('feed-items').replaceChildren(...cards);byId('feed-status').textContent=cards.length?'':'Os próximos avisos aparecerão aqui.'
  const linked=document.getElementById(location.hash.slice(1));if(linked?.classList.contains('feed-card')){linked.classList.add('highlighted');linked.scrollIntoView({block:'center',behavior:'instant'})}
 }catch(e){if(generation===feedGeneration)byId('feed-status').textContent='Você está sem acesso aos avisos agora. Verifique a internet e toque em Atualizar.'}
}
byId('refresh-feed').addEventListener('click',loadFeed)
function resumeSetup(){
 if(!document.hidden){
  if(config&&registration&&!bootPromise)return sync()
  return loadFeed()
 }
}
document.addEventListener('visibilitychange',resumeSetup)
window.addEventListener('online',()=>boot())
window.addEventListener('focus',resumeSetup)
window.addEventListener('pageshow',resumeSetup)
if('serviceWorker'in navigator){
 navigator.serviceWorker.addEventListener('controllerchange',resumeSetup)
 navigator.serviceWorker.addEventListener('message',event=>{
  if(event.data?.type!=='imperio-announcement'||typeof event.data.id!=='string')return
  if(savedClanIds?.length&&!savedClanIds.includes(event.data.clanId))receivedAnnouncementIds.add(event.data.id)
  return loadFeed()
 })
}
if(navigator.permissions)navigator.permissions.query({name:'notifications'}).then(status=>status.addEventListener('change',resumeSetup)).catch(()=>{})
window.addEventListener('hashchange',loadFeed)
function boot(){
 if(bootPromise)return bootPromise
 bootPromise=prepare().finally(()=>{bootPromise=null})
 return bootPromise
}
async function activeWorker(){
 const workers=navigator.serviceWorker
 let timer
 try{
  return await Promise.race([
   workers.register('/pwa-sw.js',{updateViaCache:'none'}).then(()=>workers.ready),
   new Promise((_,reject)=>{timer=setTimeout(()=>reject(Error('O navegador demorou para preparar os avisos.')),10000)}),
  ])
 }finally{clearTimeout(timer)}
}
async function prepare(){
 checking=true;byId('action-feedback').textContent='';render()
 let stage='AV-CONFIG'
 try{
  config=await request('/api/push/config')
  prepareClanChoices()
  stage='AV-WORKER'
  if(supported()&&(!ios||installed()))registration=await activeWorker()
  if(new URLSearchParams(location.search).has('clan'))history.replaceState(null,'',location.pathname+location.hash)
  await sync()
 }catch{checking=false;verificationFailed=permission()==='granted';showSetupFailure(stage);render()}
}
render();loadFeed();boot();feedTimer=setInterval(()=>{if(!document.hidden)loadFeed()},60000)
