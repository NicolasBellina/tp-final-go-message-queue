'use strict';
const $=id=>document.getElementById(id);
let state={running:false,events:[]}, selected=null, rendered='', busy=false;
const labels={registered:'Processus enregistré',put:'Message transmis',ack:'Confirmation retournée',error:'Routage impossible',kill:'Arrêt demandé',stopped:'Processus arrêté'};
function text(tag,value,className){const el=document.createElement(tag);el.textContent=value;if(className)el.className=className;return el;}
function inspect(event){selected=event.sequence;$('selected-label').textContent=labels[event.kind]||event.kind;$('meta').replaceChildren();for(const [key,val]of [['Identifiant',event.message.message_id||'—'],['De',event.from],['Vers',event.to||'—'],['Statut',event.message.status]]){$('meta').append(text('dt',key),text('dd',val));}let payload=event.message.message;try{payload=JSON.stringify(JSON.parse(payload),null,2);}catch{}$('payload').textContent=payload||'Aucune donnée dans ce message de contrôle.';rendered='';render();}
function render(){
 $('start').disabled=state.running||busy;$('stop').disabled=!state.running||busy;$('scenario').disabled=state.running||busy;
 const visible=state.events.filter(e=>labels[e.kind]);
 const sig=visible.length+':'+selected+':'+state.running;if(rendered===sig)return;rendered=sig;
 const sent=state.events.filter(e=>e.kind==='put').length, success=state.events.filter(e=>e.kind==='ack'&&e.message.status==='ok').length;
 const failures=state.events.filter(e=>e.kind==='error'||e.kind==='ack'&&e.message.status==='error').length;
 const pending=new Set();for(const e of state.events){if(e.kind==='put')pending.add(e.message.message_id);if(e.kind==='ack'||e.kind==='error')pending.delete(e.message.message_id);}
 $('pending').textContent=(state.running?pending.size:0)+' en attente';$('totals').textContent=success+' confirmés · '+failures+(failures===1?' erreur':' erreurs');
 for(const [id,p]of [['emitter-state','premier_proc'],['parser-state','parser']]){const stopped=state.events.some(e=>e.kind==='stopped'&&e.from===p);$(id).textContent=state.running&&!stopped?'Connecté':state.events.length?'Arrêté':'En attente';$(id).classList.toggle('active',state.running&&!stopped);}
 $('status').textContent=state.running?'Les messages circulent. Arrêt automatique à 8 secondes.':state.events.length?'Démonstration terminée. Vous pouvez inspecter les échanges.':'Prêt. Une démonstration dure 8 secondes.';
 $('summary').textContent=state.events.length?sent+' messages transmis, '+success+' confirmations, '+failures+' erreurs.':'Aucun réessai. Aucun délai d’expiration des messages.';
 if(!visible.length){if(!state.events.length&&$('events').querySelector('.empty'))return;$('events').replaceChildren(text('p','Enregistrement des processus…'));return;}
 const list=document.createDocumentFragment();for(const e of [...visible].reverse()){
  const b=text('button','','event'+(selected===e.sequence?' selected':''));b.type='button';b.setAttribute('aria-pressed',String(selected===e.sequence));b.append(text('time',e.elapsed.toFixed(2)+' s'));
  const info=document.createElement('span');info.append(text('strong',labels[e.kind]),text('small',(e.message.message_id?e.message.message_id+' · ':'')+e.from+' → '+e.to));
  b.append(info,text('span',e.message.status,'status-chip '+e.message.status));b.onclick=()=>inspect(e);list.append(b);
 }$('events').replaceChildren(list);
}
async function poll(){try{const r=await fetch('/api/state');if(!r.ok)throw Error('État du serveur indisponible');state=await r.json();render();}catch(e){$('status').textContent='Connexion au serveur interrompue. Vérifiez que Go est lancé.';}}
async function action(path,body){if(busy)return;let failure='';busy=true;rendered='';render();try{const r=await fetch(path,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});if(!r.ok)throw Error(await r.text());selected=null;await poll();}catch(e){failure=e.message;}finally{busy=false;rendered='';render();if(failure)$('status').textContent=failure;}}
$('start').onclick=()=>action('/api/run',{scenario:$('scenario').value});$('stop').onclick=()=>action('/api/stop',{});poll();setInterval(poll,250);
