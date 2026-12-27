'use strict';
const $=s=>document.getElementById(s);
const platforms=['Twitch','TikTok','Kick','YouTube'],symbols=['T','♪','K','▶'];
const codecs=['x264 · CPU','NVIDIA NVENC','NVIDIA NVENC (antigo)','Intel Quick Sync','AMD AMF'];
const esc=x=>String(x).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
let session=localStorage.getItem('rabello.panel')||'', data,locked=false,last='',ticket=0;
const modal=$('modal');
function message(id,t){$(id).hidden=!t;$(id).textContent=t||''}
function displayError(t){message(modal.open?'modalerror':'error',t)}
function showPair(){
 if(modal.open)modal.close();$('pair').hidden=false;$('config').hidden=$('dashboard').hidden=$('footer').hidden=true;
 $('badge').textContent='Parear';$('badge').className='badge';
}
async function rpc(Op,x={}){
 const resp=await fetch('/rpc',{method:'POST',headers:{'Content-Type':'application/json','Authorization':'Bearer '+session},body:JSON.stringify({Op,...x})});
 if(resp.status===401){localStorage.removeItem('rabello.panel');session='';showPair()}
 const r=await resp.json();if(r.Error)throw new Error(r.Error);return r
}
async function work(fn){
 if(locked)return;locked=true;ticket++;
 message('modalerror','');message('error','');
 const btn=modal.open?$('body').querySelector('button.action'):$('review'); const caption=btn?.textContent;
 if(btn){btn.disabled=true;if(btn.id==='review')btn.textContent='Verificando…'}
 try{await fn()}catch(e){displayError(e.message==='Failed to fetch'?'Painel desconectado. Confirme que o OBS continua aberto.':e.message)}
 finally{locked=false;if(btn){if(btn.id==='review'&&btn.textContent==='Verificando…')btn.textContent=caption;btn.disabled=false;if(data&&btn.id==='review')paint(data)}}
}
function update(op,x={}){return work(async()=>{const v=await rpc(op,x);if(modal.open)modal.close();paint(v)})}
function dialog(title,body){delete $('body').dataset.flow;$('modalTitle').textContent=title;$('body').innerHTML=body;message('modalerror','');if(!modal.open)modal.showModal();modal.scrollTop=0}
$('close').onclick=()=>{if(!locked)modal.close()};
modal.oncancel=e=>{if(locked)e.preventDefault()};
modal.onclose=()=>{$('body').replaceChildren()};
$('pairForm').onsubmit=e=>{e.preventDefault();work(async()=>{
 let r=await rpc('pair',{Pin:$('pin').value.trim()});session=r.Session;localStorage.setItem('rabello.panel',session);$('pin').value='';paint(await rpc('view'))
})};
function logo(p){return '<span aria-hidden="true" class="app '+p+'">'+symbols[platforms.indexOf(p)]+'</span>'}
function duration(n){let t=Math.max(0,Math.floor(Date.now()/1000-n));return [Math.floor(t/3600),Math.floor(t/60)%60,t%60].map(x=>String(x).padStart(2,'0')).join(':')}
function paint(v){
 data=v;$('pair').hidden=true;$('config').hidden=$('footer').hidden=$('dashboard').hidden=false;
 $('demo').hidden=!v.Simulator;renderUpdates(v.Updates);
 const flow=v.Login;
 $('resumeLogin').hidden=!flow||v.Active;
 if(flow){
   $('resumeLogin').textContent=flow.Platform+' · '+(flow.Status==='ready'?'Conferir canal':flow.Status==='error'?'Verificar login':'Ver autorização');
   if(modal.open&&$('body').dataset.flow&&$('body').dataset.flow!==flow.ID+flow.Status)loginStatus(flow)
 }else if(modal.open&&$('body').dataset.flow){modal.close();message('error','Login encerrado. Recomece em Contas.')}
 let rows=v.Rows, enabled=rows.filter(x=>x.On), any=enabled.some(x=>x.Status===2);
 let time=v.Since?' '+duration(v.Since):'';
 $('badge').textContent=!v.Online?'Sem sinal':v.Stopping?'Encerrando':v.Active?(any?'Enviando'+time:'Verificando'):v.External?'OBS ativo':'Em espera';
 $('badge').className='badge'+(any&&v.Online?' live':'');
 $('counter').textContent=enabled.length+(enabled.length===1?' selecionado':' selecionados')+' de '+rows.length;
 $('manage').disabled=$('config').disabled=v.Active;
 $('review').hidden=!v.Online||v.Active;
 $('review').disabled=!enabled.length||v.External;
 $('review').textContent=enabled.length?'Revisar live · '+enabled.length:'Selecione um canal';
 $('stop').hidden=!v.Active;$('stop').disabled=v.Stopping;
 message('note',!v.Online?'Sem retorno do OBS. Use Ferramentas → Rabello Multistream para verificar.':v.External?'O OBS está transmitindo fora do Rabello.':v.Notice);
 let result='';
 const status=['','Conectando…','Enviando','Reconectando…','Falhou ou parou','Encerrando…','Já em uso'];
 for(const p of platforms){
  let found=rows.filter(c=>c.Platform===p);
  if(!found.length)result+='<div class="row">'+logo(p)+'<div class="info"><b>'+p+'</b><small>Sem conexão</small></div><button class="add" data-add="'+p+'" '+(v.Active?'disabled':'')+'>Conectar</button></div>';
  for(const c of found){
    let desc=(c.Missing?'Falta chave · ':c.Type==='login'?'Perfil · ':c.Type==='key'?'Chave · ':c.Type==='cloud'?'Restream · ':'')+c.Label;
    if(c.Status)desc=status[c.Status]+(c.Type==='cloud'?' via Restream':'');
    result+='<div class="row '+(c.On?'on':'')+'">'+logo(p)+'<div class="info"><b>'+p+'</b><small title="'+esc(desc)+'" class="'+(c.Status===2?'sent':c.Status===4?'err':'')+'">'+esc(desc)+'</small></div>'+
      (!v.Active?'<button class="icon" data-more="'+c.ID+'" title="Opções de '+p+'" aria-label="Opções de '+p+'">⋯</button>':'')+
      (c.Missing?'<button class="add" data-fill="'+c.ID+'" '+(v.Active?'disabled':'')+'>+ Chave</button>':'<button type="button" class="switch"  role="switch" aria-label="'+p+' '+esc(c.Label)+'" aria-checked="'+c.On+'" data-id="'+c.ID+'" '+(v.Active?'disabled':'')+'><span></span></button>')+'</div>'
  }
 }
 if(result!==last){$('rows').innerHTML=result;last=result}
 const local=enabled.filter(c=>c.Type==='key'||c.Type==='login').length, relay=enabled.some(c=>c.Type==='cloud');
 const outputs=local+Number(relay),native=enabled.some(c=>c.Type==='obs');
 const details=outputs?'<strong>'+codecs[v.Codec].split(' · ')[0]+'</strong> · '+((v.Rate+160)*outputs/1000).toLocaleString('pt-BR')+' Mb/s estimados'+(native?' + OBS':''):'';
 $('network').innerHTML=details;
 let tip=v.Active?'O indicador confirma o envio do OBS. Confira a publicação nas plataformas.':'Inicie e encerre por este painel. O botão padrão do OBS controla só o perfil principal.';
 if(v.Active&&enabled.some(c=>c.Status===4))tip='Alguma saída parou. Confira a chave, o acesso e o codificador. As outras podem continuar enviando.';
 else if(!v.Active&&!rows.length)tip='Comece em Conectar. Se sua Twitch ou seu YouTube já estiver no OBS, confira Configurações → Transmissão.';
 else if(!v.Active&&relay)tip='Use um rascunho do Restream com os mesmos destinos vinculados.';
 else if(!v.Active&&enabled.some(c=>c.Cleartext))tip='Há uma conexão RTMP sem criptografia. Prefira RTMPS quando disponível.';
 $('hint').textContent=tip;
}
const siteInfo={
 Twitch:{site:'Painel do criador',action:'Abrir painel da Twitch ↗',where:'Vá em <b>Configurações → Transmissão</b> e copie a chave de transmissão principal.',benefit:'Use seu perfil do OBS ou importe a chave da sua Twitch.',app:'Crie um aplicativo do tipo <b>Public</b> no console da Twitch. A permissão solicitada é a de ler sua chave de transmissão.',uri:'http://localhost:18376/login/twitch',preset:'rtmps://ingest.global-contribute.live-video.net/app'},
 TikTok:{site:'TikTok LIVE Center',action:'Entrar no LIVE Center ↗',where:'Entre na conta que vai transmitir. Procure <b>Stream URL &amp; Key</b> e copie os dois dados.',benefit:'O TikTok precisa liberar as transmissões por computador na sua conta.',app:'No TikTok for Developers, configure o <b>Login Kit para Desktop</b> e permita <b>user.info.basic</b>. O login traz o nome do perfil. Para transmitir, adicione depois a URL e a chave fornecidas pelo LIVE Center.',uri:'http://127.0.0.1:18376/login/tiktok/'},
 Kick:{site:'Painel do criador',action:'Abrir painel da Kick ↗',where:'Em <b>Settings → Stream URL &amp; Key</b>, copie a URL e a chave do seu canal.',benefit:'Importe a conexão da Kick ou use os dados do painel do criador.',app:'Crie um aplicativo em <b>Settings → Developer</b> na Kick. Autorize <b>channel:read</b> e <b>streamkey:read</b> para trazer o canal e a chave.',uri:'http://localhost:18376/login/kick'},
 YouTube:{site:'YouTube Studio',action:'Abrir YouTube Studio ↗',where:'Na sala de controle ao vivo, escolha o canal e copie a chave compatível com <b>RTMPS</b>.',benefit:'Escolha uma chave reutilizável do canal. Confira o evento e a visibilidade no YouTube Studio.',app:'Ative a <b>YouTube Data API v3</b> no Google Cloud. Crie um cliente OAuth do tipo <b>App para computador</b>. O acesso de leitura lista as transmissões reutilizáveis do canal.',uri:'http://127.0.0.1:18376/',preset:'rtmps://a.rtmps.youtube.com:443/live2'}
};
function visit(p,app=false){return work(async()=>{await rpc(app?'platform-app':'platform-site',{Platform:p})})}
function banner(p,caption,description){return '<div class="provider">'+logo(p)+'<div><b>'+caption+'</b><p>'+description+'</p></div></div>'}
function manage(){
 dialog('Contas','<p>Escolha a plataforma que deseja conectar.</p>'+platforms.map(p=>{
 const count=data.Rows.filter(c=>c.Platform===p).length;
 return '<button class="providerRow" data-pick="'+p+'">'+logo(p)+'<span>'+p+'</span><small>'+(count?count===1?'1 perfil':count+' perfis':'Conectar')+'</small><b aria-hidden="true">›</b></button>'
 }).join('')+'<hr><button id="cloud">'+(data.Linked?'Gerenciar Restream':'Restream · opcional')+'</button>');
 for(const b of $('body').querySelectorAll('[data-pick]'))b.onclick=()=>link(b.dataset.pick);
 $('cloud').onclick=cloud;
}
function link(p){
 const info=siteInfo[p], tt=p==='TikTok', obs=p==='Twitch'||p==='YouTube';
 const missing=data.Rows.find(c=>c.Platform===p&&c.Type==='login'&&c.Missing);
 const viaOBS=obs?(data.Rows.some(c=>c.Type==='obs'&&c.Platform===p)?'O perfil de '+p+' já está disponível na lista do Rabello.':'Para entrar pelo próprio OBS, escolha <b>'+p+'</b> em <b>Configurações → Transmissão → Conectar conta</b>.'):'';
 const login='<button id="platformLogin" class="'+(tt?'':'action')+'">'+(tt?'Vincular perfil do TikTok':'Entrar com '+p)+'</button>';
 const key='<button id="direct">'+(missing?'Completar canal de '+esc(missing.Label):tt||p==='Kick'?'Adicionar URL e chave':'Adicionar por chave')+'</button>';
 const panel='<button id="platformSite" class="'+(tt?'action':'')+'">'+info.action+'</button>';
 dialog('Conectar '+p,banner(p,tt?info.site:'Conta '+p,info.benefit)+
 (tt?'<p>'+info.where+'</p>'+panel+key+'<hr><b>Login opcional</b><p>O Login Kit identifica o perfil. A URL e a chave continuam necessárias.</p>'+login:
 login+'<p class="center">Requer um aplicativo cadastrado '+(p==='YouTube'?'no Google Cloud.':'na '+p+'.')+'</p>'+
 (obs?'<p class="obsHelp">'+viaOBS+'</p>':'')+'<hr><b>Com a chave do canal</b><p>'+info.where+'</p>'+panel+key));
 $('platformSite').onclick=()=>visit(p);$('platformLogin').onclick=()=>providerLogin(p);
 $('direct').onclick=()=>keyForm(p,missing);
}
function providerLogin(p){
 const info=siteInfo[p],tt=p==='TikTok',yt=p==='YouTube';
 dialog('Entrar com '+p,banner(p,'Autorização '+p,info.app)+
 '<button id="devApp">Abrir console de aplicativos ↗</button>'+
 (yt?'<p>O aplicativo usará o retorno local do Google para desktop.</p>':'<p>Cadastre este endereço de retorno</p>')+'<code class="copy">'+info.uri+'</code>'+
 '<form id="providerForm" autocomplete="off"><label for="appClient">'+(tt?'Client key':'Client ID')+'</label><input id="appClient" required maxlength="250" autocomplete="off">'+
 (p!=='Twitch'?'<label for="appSecret">Client secret</label><input type="password" id="appSecret" required maxlength="500" autocomplete="new-password">':'')+
 '<p>Use os dados do seu próprio aplicativo. Digite sua senha apenas no site oficial. O Rabello descarta as credenciais do aplicativo após a importação.</p>'+
 '<button class="action">Autorizar '+p+' no navegador ↗</button></form><button id="goBack">Voltar</button>');
 $('devApp').onclick=()=>visit(p,true);
 $('goBack').onclick=()=>link(p);
 $('providerForm').onsubmit=e=>{e.preventDefault();work(async()=>{
 let v=await rpc('platform-login',{Platform:p,Client:$('appClient').value.trim(),Secret:$('appSecret')?.value.trim()||''});
 paint(v);loginStatus(v.Login)
 })};
}
function loginStatus(f){
 if(!f)return;
 const p=f.Platform;let content='';
 if(f.Status==='ready'){
  const old=data.Rows.find(c=>c.Type==='login'&&c.Platform===p);
  content=banner(p,'Confira o canal','Confirme a conta que vai aparecer no painel.')+
   '<label for="choices">'+(p==='YouTube'?'Canal e transmissão':'Perfil')+'</label><select id="choices">'+(f.Choices.length>1?'<option value="">Escolha uma transmissão</option>':'')+f.Choices.map((s,i)=>'<option value="'+i+'">'+esc(s)+'</option>').join('')+'</select>'+
   '<p class="choiceName" id="fullName"></p><p id="importNote"></p>'+
   (old?'<p class="warn">Isso substitui o perfil importado de '+esc(old.Label)+' e a chave associada.</p>':'')+
   '<button class="action" id="saveImport">Salvar canal</button>';
 }else if(f.Status==='error')content=banner(p,'Login interrompido',esc(f.Message))+'<button id="retryLogin">Tentar novamente</button>';
 else content=banner(p,f.Status==='loading'?'Buscando seu canal…':'Aguardando autorização','Conclua o login no site oficial e volte ao OBS. Nenhum envio começa durante a conexão.');
 dialog('Conectar '+p,content+'<button id="cancelImport">Cancelar</button>');
 $('body').dataset.flow=f.ID+f.Status;
 $('cancelImport').onclick=()=>update('cancel-login',{ID:f.ID});
 if($('retryLogin'))$('retryLogin').onclick=()=>work(async()=>{paint(await rpc('cancel-login',{ID:f.ID}));providerLogin(p)});
 if($('saveImport')){
  $('choices').onchange=()=>{
   const n=$('choices').value;
   $('fullName').textContent=f.Choices[n]||'';
   $('saveImport').disabled=n==='';
   $('importNote').textContent=n===''?'Escolha a chave que corresponde ao evento no YouTube Studio.':f.NeedKey[n]?'Você poderá selecionar este canal quando adicionar a URL e a chave da plataforma.':'O Windows protegerá a chave importada. O canal começa desmarcado.';
  };$('choices').onchange();
  $('saveImport').onclick=()=>update('import-login',{ID:f.ID,Choice:Number($('choices').value)})
 }
}
function cloud(){
 dialog('Restream','<b>Sincronizar pelo Restream</b><p>Conecte os canais em Channels no Restream e crie um rascunho Encoder RTMP sem agendamento para cada combinação usada neste serviço.</p>'+
 '<button id="channels">Abrir canais no navegador ↗</button>'+
 (data.Linked?'<button id="sync" class="action">Sincronizar canais</button>':'')+
 '<button id="oauth" class="'+(data.Linked?'':'action')+'">'+(data.Linked?'Refazer autorização':'Configurar login')+'</button>'+
 (data.Linked?'<button class="danger" id="forget">Desconectar Restream</button>':'')+
 '<button id="goBack">Voltar às contas</button>');
 $('channels').onclick=()=>work(async()=>{await rpc('channels')});$('oauth').onclick=auth;$('goBack').onclick=manage;
 if(data.Linked){$('sync').onclick=()=>update('sync');$('forget').onclick=()=>confirmBox('Remover o Restream?','Apaga a autorização e os canais do Restream deste painel. Para revogar o acesso, confira também sua conta no site.','Remover do painel',()=>update('logout'))}
}

function auth(){
 dialog('Autorizar o Rabello',
 '<p>1. Crie um aplicativo particular no Restream. Em <b>Redirect URI</b>, use</p><code>http://127.0.0.1:18376/retorno</code>'+
 '<p>Ative <b>channels.read</b> e <b>stream.read</b>.</p>'+
 '<div class="flex"><button id="apps">Aplicativos ↗</button><button id="guide">Guia ↗</button></div>'+
 '<p>2. Em <b>RTMP Setup → RTMPS</b>, copie a URL do servidor. A chave do rascunho é obtida pelo plugin.</p>'+
 '<form id="saveauth" autocomplete="off"><label for="uid">Client ID</label><input id="uid" autocomplete="off"><label for="pw">Client Secret</label><input id="pw" type="password" autocomplete="new-password">'+
 '<label for="endpoint">Servidor RTMPS do Restream</label><input id="endpoint" placeholder="rtmps://…" autocomplete="off">'+
 '<p>Use somente as credenciais do seu próprio aplicativo. Nunca informe sua senha de rede social aqui.'+(data.Configured?' Deixe os campos em branco para reutilizar os dados salvos.':'')+'</p>'+
 '<button class="action">Continuar no navegador ↗</button></form>');
 for(const op of ['apps','guide'])$(op).onclick=()=>work(async()=>{await rpc(op)});
 $('saveauth').onsubmit=e=>{e.preventDefault();update('auth',{Client:$('uid').value.trim(),Secret:$('pw').value.trim(),Server:$('endpoint').value.trim()})};
}
function keyForm(p,account){
 const info=siteInfo[p],existing=!account&&data.Rows.some(c=>c.Type==='key'&&c.Platform===p);
 dialog('Chave de '+p,banner(p,account?esc(account.Label):info.site,info.where)+
 '<button id="openCreator">'+info.action+'</button>'+
 '<form id="keyform" autocomplete="off">'+
 (account?'':'<label for="label">Nome do canal</label><input id="label" placeholder="Ex. Rabello" autocomplete="off" maxlength="48">')+
 '<label for="server">URL do servidor</label><input id="server" required placeholder="rtmps://…" autocomplete="off">'+
 '<label for="key">Chave de transmissão</label><input type="password" id="key" required autocomplete="new-password" maxlength="2048">'+
 '<p>'+(existing?'A chave manual desta plataforma será substituída. ':'')+
 (account?'Confira se os dados pertencem ao perfil indicado. ':'')+
 (p==='TikTok'?'A chave do LIVE Center pode expirar.':'Prefira RTMPS quando disponível.')+'</p><button class="action" type="submit">Salvar no Windows</button></form><button id="goBack">Voltar</button>');
 $('openCreator').onclick=()=>visit(p);$('goBack').onclick=()=>link(p);
 $('server').value=info.preset||'';
 $('keyform').onsubmit=e=>{e.preventDefault();update('key',{Platform:p,ID:account?.ID||'',Label:account?'':$('label').value.trim(),Key:$('key').value.trim(),Server:$('server').value.trim()})}
}

function confirmBox(title,msg,button,done){
 dialog(title,'<p>'+esc(msg)+'</p><button id="yes" class="stop">'+esc(button)+'</button><button id="back">Voltar</button>');
 $('back').onclick=()=>modal.close();$('yes').onclick=done
}
$('rows').onclick=e=>{
 const b=e.target.closest('button');if(!b||b.disabled)return;
 if(b.dataset.add)return link(b.dataset.add);
 const c=data.Rows.find(c=>c.ID===(b.dataset.id||b.dataset.more||b.dataset.fill));if(!c)return;
 if(b.dataset.fill)return keyForm(c.Platform,c);
 if(b.dataset.id)return update('toggle',{ID:c.ID,Platform:c.Platform,On:!c.On});
 dialog(c.Platform,'<b>'+esc(c.Label)+'</b><p>'+(c.Type==='obs'?'O destino principal segue o perfil ativo do OBS. Confira a conta em Configurações → Transmissão.':c.Type==='login'?'Perfil importado de '+c.Platform+'. Para remover o acesso do aplicativo, confira também a conta na plataforma.':c.Type==='cloud'?'Este canal foi vinculado pelo Restream. Se remover, ele poderá voltar na sincronização.':'A chave fica protegida pelo Windows. Para mudar, informe uma nova chave.')+'</p>'+(c.Type==='login'&&['TikTok','Kick','YouTube'].includes(c.Platform)?'<button id="manual">'+(c.Missing?'Adicionar URL e chave':'Atualizar chave')+'</button>':'')+'<button id="change">Opções de conexão</button>'+
 (c.Type!=='obs'?'<button id="remove" class="danger">Remover do painel</button>':''));
 $('change').onclick=()=>link(c.Platform);if($('manual'))$('manual').onclick=()=>keyForm(c.Platform,c);
 if($('remove'))$('remove').onclick=()=>confirmBox('Remover conexão?',c.Platform+' · '+c.Label,'Remover',()=>update('remove',{ID:c.ID}))
};
$('manage').onclick=manage;
$('resumeLogin').onclick=()=>loginStatus(data.Login);
$('config').onclick=()=>{
 dialog('Ajustes da live','<form id="options"><label for="title">Filtro de rascunho no Restream (opcional)</label><input id="title" maxlength="80" placeholder="Deixe vazio para escolher pelos canais"><label for="codec">Codificador das saídas do Rabello</label><select id="codec">'+codecs.map((t,i)=>'<option value="'+i+'" '+((data.Mask&(1<<i))?'':'disabled')+'>'+t+'</option>').join('')+'</select>'+
 '<label for="rate">Vídeo em kb/s por envio</label><input type="number" min="600" max="16000" id="rate" required>'+
 '<p>As saídas do Rabello compartilham vídeo H.264 e áudio AAC de 160 kb/s na faixa 1. A saída principal do OBS segue as configurações do próprio perfil.</p><button class="action">Salvar ajustes</button></form>'+
 '<hr><p>Rabello Multistream '+esc(data.Updates.Current)+' · Windows x64</p><button id="updates">Atualizações</button><button id="unpair">Sair deste painel</button>');
 $('updates').onclick=()=>updates();
 $('title').value=data.Title;$('rate').value=data.Rate;$('codec').value=data.Codec;
 $('options').onsubmit=e=>{e.preventDefault();update('settings',{Rate:Number($('rate').value),Codec:Number($('codec').value),Title:$('title').value.trim()})};
 $('unpair').onclick=()=>work(async()=>{await rpc('unpair');localStorage.removeItem('rabello.panel');session='';showPair()})
};
$('review').onclick=()=>work(async()=>{
 const p=await rpc('review');
 dialog('Conferir destinos','<p>Seu programa do OBS será enviado para</p><ul>'+p.Names.map(n=>'<li>'+esc(n)+'</li>').join('')+'</ul>'+
 (p.Cloud?'<p>Restream · <b>'+esc(p.Draft||'Rascunho sem título')+'</b>. A live usará o título e a privacidade desse rascunho.</p>':'')+
 (data.Rows.some(c=>c.On&&c.Cleartext)?'<p class="warn">Há envio RTMP sem criptografia.</p>':'')+
 (data.Rows.some(c=>c.On&&c.Platform==='TikTok'&&c.Type!=='cloud')?'<p class="warn">Confira se a chave pertence à conta selecionada no LIVE Center.</p>':'')+
 '<p>Confira a cena e o áudio. Use Encerrar saídas neste painel para parar todos os envios.</p><button id="go" class="action">Iniciar transmissão</button><button id="cancel">Voltar</button>');
 $('cancel').onclick=()=>modal.close();
 $('go').onclick=()=>{if(locked)return;$('go').textContent='Preparando…';$('cancel').disabled=true;work(async()=>{try{const r=await rpc('start',{Nonce:p.Nonce});modal.close();paint(r)}finally{if($('go')){$('go').hidden=true;$('cancel').disabled=false}}})};
});
$('stop').onclick=()=>confirmBox('Encerrar a live?','Serão interrompidas todas as saídas iniciadas pelo Rabello.','Encerrar agora',()=>update('stop'));
async function poll(){
 if(!session){showPair();return}
 if(locked)return;const id=++ticket;
 try{const v=await rpc('view');if(id===ticket&&!locked){paint(v);if($('error').dataset.offline){message('error','');delete $('error').dataset.offline}}}
 catch(e){if(session){$('error').dataset.offline='1';message('error','Sem conexão. Confira o OBS e use Ferramentas → Rabello Multistream se precisar encerrar as saídas.');$('review').disabled=true}}
}
poll();setInterval(poll,1300);


function renderUpdates(u){
 const btn=$('updateNotice');
 btn.hidden=data.Active||(!u.Ready&&!u.Warning);
 btn.textContent=u.Warning?'Verificar atualizações do Rabello':'Versão '+u.Ready+' pronta · instalação ao fechar o OBS';
 if(!$('updateState'))return;
 const state=u.Warning||u.Message||(u.Enabled?'Atualizações ativadas':'');
 if($('updateState').textContent!==state)$('updateState').textContent=state;
 $('updateState').className=u.Warning?'warn':u.Enabled?'sent':'muted';
 if($('checkNow'))$('checkNow').disabled=u.Busy;
}
function updates(replace=false){
 const u=data.Updates,setup=!u.Enabled||replace;
 const intro='<div class="release"><div><b>Rabello Multistream</b><small>Windows x64  ·  '+esc(u.Current)+'</small></div><span class="badge '+(u.Enabled?'live':'')+'">'+(u.Enabled?'Ativo':'Inativo')+'</span></div>'+
 '<p id="updateState" role="status"></p><p>O Rabello consulta o GitHub ao abrir o OBS e a cada 5 min. Instala ao fechar o OBS.</p>';
 const form='<hr><b>Acesso ao repositório privado</b>'+
 '<p>Em <b>Only select repositories</b>, escolha <b>rabello-multistream</b>. Confira <b>Contents → Read-only</b>.</p>'+
 '<button id="getToken">Criar token no GitHub ↗</button>'+
 '<form id="autoForm" autocomplete="off"><label for="githubKey">Token de leitura do GitHub</label>'+
 '<input id="githubKey" type="password" autocomplete="off" spellcheck="false" placeholder="github_pat_…" required maxlength="512">'+
 '<p>O Windows protege o token no seu perfil. Renove-o quando expirar.</p>'+
 '<button class="action" type="submit">'+(replace?'Substituir token':'Ativar atualizações')+'</button></form>';
 const controls='<button id="checkNow" class="action">Verificar agora</button><button id="renew">Trocar token</button><button id="disableAuto" class="danger">Desativar e remover token</button>';
 dialog('Atualizações',intro+(setup?form:controls)+'<button id="returnOptions">Voltar</button>');
 $('returnOptions').onclick=()=>replace?updates():$('config').click();
 const action=(op,x)=>work(async()=>{paint(await rpc(op,x));updates()});
 if(setup){
   $('getToken').onclick=()=>work(async()=>{await rpc('github-token')});
   $('autoForm').onsubmit=e=>{
     e.preventDefault();
     const Secret=$('githubKey').value.trim();
     $('githubKey').value='';
     action('set-auto',{Secret})
   }
 }else{
   $('checkNow').onclick=()=>action('check-now');
   $('renew').onclick=()=>updates(true);
   $('disableAuto').onclick=()=>confirmBox('Desativar atualizações?','O Rabello vai remover o token do perfil e cancelar qualquer instalação pendente. Você pode revogar o token também no GitHub.','Desativar',()=>action('disable-auto'))
 }
 renderUpdates(u)
}
$('updateNotice').onclick=()=>updates();
