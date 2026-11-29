<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { adminAPI } from './admin-api.js'
import { createAnnouncementVault } from './announcement-vault.js'
import { announcementEventBlock } from './announcement-events.js'
const props=defineProps({clanId:String,war:Object,warLoading:Boolean})
const clanVault=createAnnouncementVault('clans/'+props.clanId,'X-Clan-Announcements-Session')
const vault=createAnnouncementVault('custom','X-Notifications-Session')
const timerVault=createAnnouncementVault('timer','X-Super-Notifications-Session')
const data=ref(null),error=ref(''),feedback=ref(''),busy=ref(false),loading=ref(true),title=ref(''),body=ref(''),now=ref(Date.now()),offset=ref(0)
const sentNoticeURL=ref('')
const availabilityReady=ref(false)
const installURL='https://imperiobarbaro.com.br/instalar'
let generation=0,timer,poll,refreshing=false
const timestamp=computed(()=>Math.floor((now.value+offset.value)/1000))
const clanAccess=computed(()=>clanVault.unlocked.value&&Array.isArray(data.value?.templates))
function remaining(kind){return Math.max(0,(data.value?.cooldowns?.[kind]||0)-timestamp.value)}
function waitLabel(kind){const n=remaining(kind);return n?`Disponível em ${Math.floor(n/60)}:${String(n%60).padStart(2,'0')}`:'Enviar aviso'}
function eventBlock(kind){return announcementEventBlock(kind,availabilityReady.value?data.value?.availability:null,timestamp.value)}
async function load(silent=false,force=false){
 if(silent&&refreshing&&!force)return
 const current=++generation,clan=props.clanId
 const requestedAt=Date.now()
 refreshing=true
 if(force)availabilityReady.value=false
 if(!silent){loading.value=true;data.value=null;error.value='';availabilityReady.value=false}
 try{
  const url='/api/announcements?clan='+encodeURIComponent(clan)
  const value=clanVault.unlocked.value?await clanVault.request(url):await adminAPI(url)
  if(current!==generation)return
  data.value=value
  now.value=Date.now()
  availabilityReady.value=Number.isSafeInteger(value.serverTime)&&value.serverTime>0&&now.value>=requestedAt&&now.value-requestedAt<=60000
  if(availabilityReady.value)offset.value=value.serverTime*1000-now.value
 }
 catch(e){if(current===generation){error.value=e.message;availabilityReady.value=false}}
 finally{if(current===generation){loading.value=false;refreshing=false}}
}
async function send(kind){
 now.value=Date.now()
 if(busy.value||!clanAccess.value||remaining(kind)||eventBlock(kind))return
 const clan=props.clanId
 busy.value=true;error.value='';feedback.value='';sentNoticeURL.value=''
 try{
  const input={clanId:clan,kind,...(kind==='custom'?{title:title.value,body:body.value}:{})}
  const senderSubscription=await currentDeviceSubscription()
  if(senderSubscription)input.senderSubscription=senderSubscription
  now.value=Date.now()
  if(clan!==props.clanId||!clanAccess.value)return
  const blocked=eventBlock(kind)
  if(blocked){error.value=blocked;return}
  const options={method:'POST',body:JSON.stringify(input)}
  const result=kind==='custom'?await vault.request('/api/announcements/custom',options,clanVault.request):await clanVault.request('/api/announcements',options)
  if(!clanAccess.value)return
  feedback.value=`Aviso na fila para ${result.queued} celular(es). Acompanhe o envio abaixo.`
  sentNoticeURL.value='/app#'+encodeURIComponent(result.id)
  data.value.cooldowns[kind]=result.nextAt
  if(kind==='custom'){title.value='';body.value=''}
 }catch(e){if(clan===props.clanId){error.value=e.message;availabilityReady.value=false;if([401,423].includes(e.status)&&kind==='custom')vault.lock(e.message)}}
 finally{busy.value=false;await load(true,true)}
}
async function currentDeviceSubscription(){
 try{
  if(window.Notification?.permission!=='granted')return
  const registration=await navigator.serviceWorker?.getRegistration('/app')
  const subscription=await registration?.pushManager.getSubscription()
  return subscription?.toJSON()
 }catch{}
}
function date(n){return new Date(n*1000).toLocaleString('pt-BR')}
async function copy(){try{await navigator.clipboard.writeText(installURL);feedback.value='Link de instalação copiado.'}catch{feedback.value='Copie o link de instalação exibido acima.'}}
async function resetTimer(kind){
 now.value=Date.now()
 if(busy.value||!clanAccess.value||!timerVault.unlocked.value||eventBlock(kind))return
 const clan=props.clanId
 busy.value=true;error.value='';feedback.value=''
 try{await timerVault.request('/api/announcements/timer/reset',{method:'POST',body:JSON.stringify({clanId:clan,kind})},clanVault.request);if(clanAccess.value)feedback.value='Intervalo liberado para este botão. O próximo envio inicia uma nova hora.'}
 catch(e){if(clan===props.clanId){error.value=e.message;availabilityReady.value=false}}
 finally{busy.value=false;await load(true,true)}
}
function resumeAccess(){if(!document.hidden){now.value=Date.now();availabilityReady.value=false;clanVault.resume();vault.resume();timerVault.resume();if(!busy.value)load(true)}}
function lockAll(){clanVault.lock();vault.lock();timerVault.lock()}
watch(clanVault.unlocked,unlocked=>{
 if(!unlocked){vault.lock();timerVault.lock();title.value='';body.value='';feedback.value='';sentNoticeURL.value=''}
 load()
})
onMounted(()=>{document.addEventListener('visibilitychange',resumeAccess);window.addEventListener('pageshow',resumeAccess);load();timer=setInterval(()=>{now.value=Date.now()},1000);poll=setInterval(()=>{if(!document.hidden&&!busy.value)load(true)},15000)})
onUnmounted(()=>{document.removeEventListener('visibilitychange',resumeAccess);window.removeEventListener('pageshow',resumeAccess);clanVault.dispose();vault.dispose();timerVault.dispose();generation++;clearInterval(timer);clearInterval(poll)})
</script>
<template>
 <section class="announcements-panel">
  <div class="announcements-intro"><div><small>O IMPÉRIO NO CELULAR</small><h2>Um toque. Um lembrete.</h2><p>Os membros recebem os avisos dos clãs que selecionaram. Para receber seus próprios envios, ative os avisos neste navegador.</p></div><div class="install-share"><label>Link para os novos membros<input :value="installURL" readonly aria-label="Link de instalação"></label><button class="secondary" @click="copy">Copiar link</button><a href="/app" target="_blank" rel="noopener">Ativar avisos neste navegador ↗</a></div></div>
  <p v-if="loading" role="status">Carregando comunicados…</p>
  <p v-if="error" class="notice error" role="alert">{{ error }} <button :disabled="busy" @click="load()">Atualizar</button></p>
  <p v-if="feedback" class="notice" role="status">{{ feedback }} <a v-if="sentNoticeURL" :href="sentNoticeURL" target="_blank" rel="noopener">Ver aviso no app ↗</a></p>
  <div v-if="data" class="announcement-reach"><strong>{{ data.subscribers }}</strong><span>inscrições ativas · {{ data.clanName }}</span><span>Intervalo de <b>1 hora por botão</b></span></div>
  <section v-if="data" class="custom-announcement">
   <div class="section"><h2>Comunicados · {{ data.clanName }}</h2><button v-if="clanVault.unlocked.value" type="button" class="secondary" @click="lockAll">Bloquear clã</button></div>
   <p v-if="!data.clanConfigured" class="notice">A senha de comunicados deste clã ainda precisa ser configurada.</p>
   <form v-else-if="!clanVault.unlocked.value" @submit.prevent="clanVault.unlock">
    <label>Senha de comunicados do clã<input v-model="clanVault.password.value" type="password" autocomplete="off" required :disabled="clanVault.busy.value"></label>
    <button class="primary" :disabled="clanVault.busy.value">{{ clanVault.busy.value?'Desbloqueando…':'Desbloquear comunicados' }}</button>
   </form>
   <p v-if="clanVault.error.value" role="alert">{{ clanVault.error.value }}</p>
  </section>
  <template v-if="clanAccess">
   <p v-if="!data.subscribers" class="notice">Nenhum celular inscrito neste clã. Compartilhe o link de instalação ou ative os avisos neste navegador.</p>
   <section class="timer-access custom-announcement"><div class="section"><div><small>ACESSO PROTEGIDO</small><h2>Liberar intervalo</h2><p>Use a senha de liberação para antecipar um botão. Isso não envia um aviso e mantém a regra das 12 horas de guerra.</p></div><button v-if="timerVault.unlocked.value" class="secondary" @click="timerVault.lock()">Bloquear liberação</button></div>
    <p v-if="!data.timerConfigured" class="notice">A senha de liberação do intervalo ainda não foi configurada.</p>
    <form v-else-if="!timerVault.unlocked.value" @submit.prevent="timerVault.unlock"><label>Senha de liberação do intervalo<input v-model="timerVault.password.value" type="password" autocomplete="off" required :disabled="timerVault.busy.value"></label><button class="secondary" :disabled="timerVault.busy.value">{{ timerVault.busy.value?'Desbloqueando…':'Desbloquear liberação' }}</button></form>
    <p v-else class="notice">Liberação disponível por até dez minutos, mesmo ao trocar de aplicativo ou recarregar a página. Use “Liberar agora” no botão desejado.</p><p v-if="timerVault.error.value" role="alert">{{ timerVault.error.value }}</p>
   </section>
   <div class="announcement-grid"><article v-for="item in data.templates" :key="item.kind" class="announcement-card"><small>{{ data.clanName }} · {{ item.label }}</small><h3>{{ item.title }}</h3><p>{{ item.body }}</p><small v-if="eventBlock(item.kind)&&remaining(item.kind)>0" class="announcement-cooldown">Intervalo do botão: {{ waitLabel(item.kind) }}</small><button class="primary" :disabled="busy||remaining(item.kind)>0||!!eventBlock(item.kind)" @click="send(item.kind)">{{ eventBlock(item.kind)||waitLabel(item.kind) }}</button><button v-if="remaining(item.kind)>0&&timerVault.unlocked.value" class="secondary" :disabled="busy||!!eventBlock(item.kind)" @click="resetTimer(item.kind)">Liberar agora</button></article></div>
   <section class="custom-announcement"><div class="section"><div><small>ACESSO PROTEGIDO</small><h2>Aviso personalizado</h2><p>Use a senha exclusiva de avisos personalizados. O acesso dura até dez minutos, mesmo ao trocar de aplicativo ou recarregar a página.</p></div><button v-if="vault.unlocked.value" class="secondary" @click="vault.lock()">Bloquear</button></div>
    <p v-if="!data.customConfigured" class="notice">A senha de avisos personalizados ainda não foi configurada.</p>
    <form v-else-if="!vault.unlocked.value" @submit.prevent="vault.unlock"><label>Senha de avisos personalizados<input v-model="vault.password.value" type="password" autocomplete="off" required :disabled="vault.busy.value"></label><button class="primary" :disabled="vault.busy.value">{{ vault.busy.value?'Desbloqueando…':'Desbloquear' }}</button><p v-if="vault.error.value" role="alert">{{ vault.error.value }}</p></form>
    <form v-else @submit.prevent="send('custom')"><label>Título<input v-model="title" maxlength="70" required placeholder="Ex.: Reunião da liderança"></label><label>Mensagem curta<textarea v-model="body" maxlength="240" required rows="3" placeholder="Escreva o que o membro precisa saber ou fazer."></textarea><small>{{ body.length }}/240</small></label><div v-if="title||body" class="announcement-preview"><small>PRÉVIA NO CELULAR · {{ data.clanName }}</small><strong>{{ title||'Título do aviso' }}</strong><p>Clã: {{ data.clanName }}<br>{{ body||'Mensagem do aviso' }}</p></div><button class="primary" :disabled="busy||remaining('custom')>0||!title.trim()||!body.trim()">{{ waitLabel('custom') }}</button><button v-if="remaining('custom')>0&&timerVault.unlocked.value" type="button" class="secondary" :disabled="busy" @click="resetTimer('custom')">Liberar agora</button></form>
   </section>
   <section class="announcement-history"><div class="section"><h2>Últimos 10 comunicados</h2><button class="secondary" :disabled="busy" @click="load(true)">Atualizar envios</button></div><p class="report-note">Aceito pelo serviço de push não confirma leitura. Som, destaque e entrega dependem das configurações do celular. Avisos pendentes expiram em uma hora. Os 10 comunicados mais recentes ficam no histórico; os anteriores são apagados após concluir os envios.</p><p v-if="!data.items.length">Nenhum comunicado enviado neste clã.</p><article v-for="item in data.items" :key="item.id"><small>{{ date(item.createdAt) }}</small><h3>{{ item.title }}</h3><p>{{ item.body }}</p><p class="report-note">{{ item.accepted }} aceito(s) pelo serviço · {{ item.pending }} na fila · {{ item.failed }} sem entrega · {{ item.recipients }} destinatário(s)</p><a :href="'/app#'+encodeURIComponent(item.id)" target="_blank" rel="noopener">Ver aviso no app ↗</a></article></section>
  </template>
 </section>
</template>
<style scoped>
.announcements-intro{display:flex;justify-content:space-between;gap:32px;padding:24px 0}.announcements-intro h2{font-size:28px;margin:10px 0}.announcements-intro p{max-width:540px;line-height:1.7;color:#656a5c}.install-share{min-width:260px;align-self:center}.install-share input{width:100%;margin:8px 0}.announcement-reach{display:flex;align-items:center;gap:12px;padding:18px 22px;background:#e4e6d8;margin:18px 0 24px;flex-wrap:wrap}.announcement-reach>strong{font-size:30px}.announcement-reach>span:last-child{margin-left:auto;font-size:12px}.timer-access{margin-bottom:24px}.install-share a{display:block;margin-top:14px;color:#655127}.announcement-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(260px,1fr));gap:18px}.announcement-card{display:flex;flex-direction:column;padding:26px;border:1px solid #cecbb9;border-top:3px solid #a57d29;background:#f8f6ed}.announcement-card small{color:#7c6533}.announcement-card h3{line-height:1.5;margin:16px 0 10px;font-size:19px}.announcement-card p{line-height:1.7;flex:1;color:#5a614f}.announcement-card button{margin-top:18px;min-height:46px;white-space:normal}.custom-announcement{padding:28px;border:1px solid #c9c4b1;margin-top:32px}.custom-announcement form{display:grid;gap:18px;max-width:600px}.custom-announcement label{display:grid;gap:8px}.custom-announcement input,.custom-announcement textarea{width:100%;padding:12px;font:inherit}.custom-announcement form>button{justify-self:start;min-height:44px}.announcement-preview{padding:20px;background:#22291f;color:#f7f2de;border-left:4px solid #d9ac4a;overflow-wrap:anywhere}.announcement-preview strong{display:block;margin-top:12px}.announcement-preview p{line-height:1.6;white-space:pre-line}.announcement-history{margin-top:32px}.announcement-history article{padding:18px 0;border-bottom:1px solid #d1cfbf}.announcement-history h3{margin:10px 0}.announcement-history p{line-height:1.7;white-space:pre-line;overflow-wrap:anywhere}button:disabled{opacity:.55;cursor:not-allowed}@media(max-width:700px){.announcements-intro{display:block}.install-share{margin-top:24px}.announcement-reach>span:last-child{margin-left:0}.custom-announcement{padding:20px}}
</style>
