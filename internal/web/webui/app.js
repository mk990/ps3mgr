const state={games:[],consoles:[],queue:[],selected:new Set(),console:null,filter:'all',search:'',sort:'title',ps2Games:[],usb:[],ps2Queue:[],ps2FPKGQueue:[],ps2FPKGStatus:{ready:false},ps2Selected:new Set(),ps2USB:'',ps2Filter:'all',ps2Search:'',ps2Sort:'title',ps4Games:[],ps4Consoles:[],ps4Queue:[],ps4Selected:new Set(),ps4Expanded:new Set(),ps4Console:null,ps4Filter:'all',ps4Search:'',ps4Sort:'title',ps4RPIPort:12800,ps5Games:[],ps5Consoles:[],ps5Queue:[],ps5Selected:new Set(),ps5Console:null,ps5Filter:'all',ps5Search:'',ps5Sort:'title'};
const $=id=>document.getElementById(id);
const api=async(url,options={})=>{const response=await fetch(url,{headers:{'Content-Type':'application/json'},...options});if(!response.ok){let body={};try{body=await response.json()}catch{}throw new Error(body.error||`Request failed (${response.status})`)}return response.status===204?null:response.json()};
function singleflight(fn){let running=false,pending=false;const wrapped=async(...args)=>{if(running){pending=true;return}running=true;try{await fn(...args)}finally{running=false;if(pending){pending=false;wrapped(...args)}}};return wrapped}
const asArray=value=>Array.isArray(value)?value:[];
const formatBytes=n=>{if(!n)return'0 B';const units=['B','KB','MB','GB','TB'];let i=0;while(n>=1024&&i<units.length-1){n/=1024;i++}return`${n.toFixed(i<2?0:1)} ${units[i]}`};
const formatTime=s=>{if(!s)return'—';const m=Math.floor(s/60);return m?`${m}m ${s%60}s`:`${s}s`};
const viewPaths={dashboard:'/dashboard',ps2games:'/ps2-games',ps2usb:'/ps2-usb',ps2queue:'/ps2-queue',games:'/ps3-games',consoles:'/ps3-consoles',scan:'/ps3-scan',queue:'/ps3-queue',ps4games:'/ps4-games',ps4consoles:'/ps4-consoles',ps4scan:'/ps4-scan',ps4queue:'/ps4-queue',ps5games:'/ps5-games',ps5consoles:'/ps5-consoles',ps5scan:'/ps5-scan',ps5queue:'/ps5-queue'},pathViews=Object.fromEntries(Object.entries(viewPaths).map(([view,path])=>[path,view]));
function showView(name,push=true){document.querySelectorAll('.view').forEach(v=>v.classList.toggle('active',v.id===name));document.querySelectorAll('.nav').forEach(v=>v.classList.toggle('active',v.dataset.view===name));$('pageTitle').textContent={dashboard:'Dashboard',ps2games:'PS2 Game Library',ps2usb:'PS2 USB Devices',ps2queue:'PS2 Transfer Queue',games:'PS3 Game Library',consoles:'PS3 Consoles',scan:'Network Scan',queue:'PS3 Transfer Queue',ps4games:'PS4 Package Library',ps4consoles:'PS4 Consoles',ps4scan:'PS4 Network Scan',ps4queue:'PS4 Install Queue',ps5games:'PS5 Game Library',ps5consoles:'PS5 Consoles',ps5scan:'PS5 Network Scan',ps5queue:'PS5 Queue'}[name];$('eyebrow').textContent={dashboard:'PLATFORM OVERVIEW',ps2games:'LOCAL ISO COLLECTION',ps2usb:'OPL USB TARGETS',ps2queue:'OPL / USB ACTIVITY',games:'LOCAL PS3 COLLECTION',consoles:'CONNECTED HARDWARE',scan:'DISCOVERY',queue:'FTP ACTIVITY',ps4games:'LOCAL PKG COLLECTION',ps4consoles:'REMOTE PACKAGE INSTALLER',ps4scan:'API 12800 DISCOVERY',ps4queue:'REMOTE PKG ACTIVITY',ps5games:'LOCAL PS5 COLLECTION',ps5consoles:'ETAHEN HARDWARE',ps5scan:'FTP 2121 DISCOVERY',ps5queue:'PS5 ACTIVITY'}[name];if(push&&viewPaths[name]&&location.pathname!==viewPaths[name])history.pushState({view:name},'',viewPaths[name])}
document.querySelectorAll('[data-view]').forEach(button=>button.addEventListener('click',event=>{event.preventDefault();showView(button.dataset.view)}));window.addEventListener('popstate',()=>showView(pathViews[location.pathname]||'dashboard',false));showView(pathViews[location.pathname]||'dashboard',false);
function toast(message,type=''){const el=document.createElement('div');el.className=`toast ${type}`;el.textContent=message;$('toasts').append(el);setTimeout(()=>el.remove(),4500)}
function bindGameCards(selector,selectedGames,render){document.querySelectorAll(selector).forEach(card=>{const toggle=()=>{const id=card.dataset.game;selectedGames.has(id)?selectedGames.delete(id):selectedGames.add(id);render(id)};card.onclick=toggle;card.onkeydown=event=>{if(event.key==='Enter'||event.key===' '){event.preventDefault();toggle()}}})}
async function loadPS2Games(){try{state.ps2Games=asArray(await api('/api/ps2/games'));$('statPS2Games').textContent=state.ps2Games.length;renderPS2Games()}catch(error){$('ps2GameGrid').innerHTML=`<div class="empty">${escapeHTML(error.message)}</div>`}}
async function loadPS2CoverStatus(){const el=$('ps2CoverStatus');try{const status=await api('/api/ps2/covers/status'),path=escapeHTML(status.cache_dir||'covers/');if(!status.enabled){el.innerHTML=`<strong>Local cover cache:</strong> downloads are disabled. Existing images are read from <code>${path}</code>.`;return}if(status.error){el.innerHTML=`<strong>Cover cache unavailable:</strong> <code>${path}</code><br><span class="status failed">${escapeHTML(status.error)}</span>`;return}el.innerHTML=`<strong>Local cover cache ready:</strong> <code>${path}</code> inside the container · ${status.images||0} cached image${status.images===1?'':'s'}. Missing known serials are downloaded once and then served offline.`}catch(error){el.innerHTML=`<strong>Cover cache status failed:</strong> <span class="status failed">${escapeHTML(error.message)}</span>`}}
async function loadPS2FPKGStatus(){const el=$('ps2FPKGStatus');try{const status=await api('/api/ps2/fpkg/status');state.ps2FPKGStatus=status;el.innerHTML=status.ready?`<strong>PS4 FPKG converter ready:</strong> output goes to <code>${escapeHTML(status.output_dir)}</code>. Conversion runs in-process with the built-in PS4 package writer; no external tools are required.`:`<strong>PS4 FPKG converter unavailable:</strong> <span class="status failed">${escapeHTML(status.message||'configuration is incomplete')}</span>`;renderPS2Selection()}catch(error){state.ps2FPKGStatus={ready:false};el.innerHTML=`<strong>FPKG status failed:</strong> <span class="status failed">${escapeHTML(error.message)}</span>`;renderPS2Selection()}}
function displayedPS2Games(){const q=state.ps2Search.toLowerCase();return state.ps2Games.filter(g=>(!q||g.title.toLowerCase().includes(q)||(g.id||'').toLowerCase().includes(q))&&(state.ps2Filter==='all'||(state.ps2Filter==='installed')===!!g.usb_installed)).sort((a,b)=>state.ps2Sort==='size'?b.size-a.size:a.title.localeCompare(b.title))}
function renderPS2Games(){const list=displayedPS2Games();$('ps2GameGrid').classList.toggle('empty',!list.length);$('ps2GameGrid').innerHTML=list.length?list.map(game=>{const selected=state.ps2Selected.has(game.public_id),job=[...state.ps2Queue].reverse().find(j=>j.game.public_id===game.public_id),status=job?job.state:(game.usb_installed?'INSTALLED':game.opl_ready?'OPL_READY':'ID_UNKNOWN');return`<article class="game-card ps2-game-card ${selected?'selected':''}" role="button" tabindex="0" aria-pressed="${selected}" aria-label="${attr(`${selected?'Deselect':'Select'} ${game.title}`)}" data-game="${attr(game.public_id)}"><div class="cover">${game.cover_url?`<img loading="lazy" src="${attr(game.cover_url)}" alt="">`:`<span class="placeholder">PS2</span>`}</div><div class="game-body"><h3 class="game-title" title="${attr(game.title)}">${escapeHTML(game.title)}</h3><div class="game-meta"><span>${escapeHTML(game.id||'unknown')}</span><span>${formatBytes(game.size)}</span></div><div class="game-meta"><span>${escapeHTML(game.iso_filename)}</span></div><span class="status ${status.toLowerCase()}">${labelState(status)}</span></div></article>`}).join(''):'No PS2 games match this view.';bindGameCards('.ps2-game-card',state.ps2Selected,renderPS2Games);renderPS2Selection()}
function renderPS2Selection(){let size=0;state.ps2Games.forEach(g=>{if(state.ps2Selected.has(g.public_id))size+=g.size});$('ps2SelectionCount').textContent=`${state.ps2Selected.size} game${state.ps2Selected.size===1?'':'s'} selected`;$('ps2SelectionSize').textContent=formatBytes(size);$('ps2InstallSelected').disabled=!state.ps2Selected.size||!state.ps2USB;$('ps2BuildFPKG').disabled=!state.ps2Selected.size||!state.ps2FPKGStatus.ready}
$('ps2Search').oninput=e=>{state.ps2Search=e.target.value;renderPS2Games()};$('ps2Filter').onchange=e=>{state.ps2Filter=e.target.value;renderPS2Games()};$('ps2Sort').onchange=e=>{state.ps2Sort=e.target.value;renderPS2Games()};$('ps2SelectAll').onclick=()=>{displayedPS2Games().forEach(g=>state.ps2Selected.add(g.public_id));renderPS2Games()};$('ps2SelectMissing').onclick=()=>{state.ps2Selected.clear();state.ps2Games.filter(g=>!g.usb_installed).forEach(g=>state.ps2Selected.add(g.public_id));renderPS2Games()};$('ps2SelectNone').onclick=()=>{state.ps2Selected.clear();renderPS2Games()};
async function loadUSB(){try{const discovery=await api('/api/ps2/usb/status');state.usb=discovery.targets||[];if(state.ps2USB&&!state.usb.some(target=>target.id===state.ps2USB)){state.ps2USB='';state.ps2Selected.clear();toast('The selected PS2 USB target is no longer available','error')}$('statUSB').textContent=state.usb.length;const issues=(discovery.issues||[]).map(issue=>`${issue.path}: ${issue.reason}`).join(' · ');$('usbDiscoveryStatus').innerHTML=`Root: <strong>${escapeHTML(discovery.root)}</strong> · Mode: ${escapeHTML(discovery.mode||'unknown')} · ${state.usb.length} target${state.usb.length===1?'':'s'}${issues?`<br><span class="status failed">${escapeHTML(issues)}</span>`:''}`;const select=$('ps2Target');select.innerHTML='<option value="">Select USB target…</option>'+state.usb.map(u=>`<option value="${attr(u.id)}" ${u.id===state.ps2USB?'selected':''}>${escapeHTML(u.name)} — ${formatBytes(u.free_bytes)} free</option>`).join('');renderUSB();renderPS2Selection()}catch(error){$('usbDiscoveryStatus').textContent=error.message;toast(error.message,'error')}}
function renderUSB(){const el=$('ps2USBGrid');el.classList.toggle('empty',!state.usb.length);el.innerHTML=state.usb.length?state.usb.map(u=>{const fatClass=u.fat32_status==='COMPATIBLE'?'installed':u.fat32_status==='INCOMPATIBLE'?'failed':'id_unknown';return`<article class="console-card ${state.ps2USB===u.id?'selected':''}"><p class="eyebrow">PLAYSTATION 2 / OPL</p><h3>${escapeHTML(u.name)}</h3><p>Mount: ${escapeHTML(u.mount_path)}</p><p>Filesystem: <strong>${escapeHTML(u.filesystem||'unknown')}</strong></p><p><span class="status ${fatClass}">FAT32: ${escapeHTML(u.fat32_status||'UNKNOWN')}</span></p><p class="compat-detail">${escapeHTML(u.compatibility_note||'Verify FAT32 on the Docker host.')}</p><p><span class="${u.read_only?'status failed':'online'}">● ${u.read_only?'Read only':'Available'}</span> · ${formatBytes(u.free_bytes)} free</p><p>OPL: ${u.opl_ready?'Compatible layout detected':'Not initialized'}</p><div class="console-actions"><button class="button ${state.ps2USB===u.id?'ghost':'primary'} select-usb" data-id="${attr(u.id)}">${state.ps2USB===u.id?'Selected':'Use '+escapeHTML(u.name)}</button><button class="button ghost prepare-usb" data-id="${attr(u.id)}" ${u.read_only?'disabled':''}>Initialize OPL Layout</button></div></article>`}).join(''):'No PS2 USB devices detected.<br>Make sure the USB filesystem is mounted inside the container.';document.querySelectorAll('.select-usb').forEach(button=>button.onclick=()=>selectUSB(button.dataset.id));document.querySelectorAll('.prepare-usb').forEach(button=>button.onclick=()=>prepareUSB(button))}
async function prepareUSB(button){const original=button.textContent;button.disabled=true;button.textContent='Initializing…';try{const target=await api(`/api/ps2/usb/${encodeURIComponent(button.dataset.id)}/prepare`,{method:'POST'});toast(`${target.name} OPL layout initialized`,'success');await loadUSB()}catch(error){toast(error.message,'error')}finally{button.disabled=false;button.textContent=original}}
async function selectUSB(id){state.ps2USB=id;$('ps2Target').value=id;renderUSB();renderPS2Selection();try{const compared=asArray(await api(`/api/ps2/compare/${encodeURIComponent(id)}`));state.ps2Games=compared.map(item=>({...item.game,usb_installed:item.installed}));renderPS2Games();toast(`${id} selected for PS2 installs`,'success')}catch(error){toast(error.message,'error')}}
$('ps2Target').onchange=e=>e.target.value?selectUSB(e.target.value):(state.ps2USB='',renderPS2Selection());$('refreshUSB').onclick=loadUSB;
$('ps2InstallSelected').onclick=async()=>{try{const count=state.ps2Selected.size;await api('/api/ps2/queue',{method:'POST',body:JSON.stringify({usb_id:state.ps2USB,game_ids:[...state.ps2Selected]})});state.ps2Selected.clear();await loadPS2Queue();renderPS2Games();toast(`${count} PS2 games added to the PS2 queue`,'success');showView('ps2queue')}catch(error){toast(error.message,'error')}};
$('ps2BuildFPKG').onclick=async()=>{try{const count=state.ps2Selected.size;await api('/api/ps2/fpkg/queue',{method:'POST',body:JSON.stringify({game_ids:[...state.ps2Selected]})});state.ps2Selected.clear();await loadPS2FPKGQueue();renderPS2Games();toast(`${count} PS2 games queued for PS4 FPKG conversion`,'success');showView('ps2queue')}catch(error){toast(error.message,'error')}};
const loadPS2Queue=singleflight(async()=>{try{state.ps2Queue=asArray(await api('/api/ps2/queue'));renderPS2Queue();renderPS2Games()}catch(error){toast(error.message,'error')}});
function renderPS2Queue(){const active=state.ps2Queue.filter(j=>!['COMPLETED','FAILED','CANCELLED'].includes(j.state));$('ps2QueueBadge').textContent=active.length;$('statPS2Queue').textContent=active.length;$('statPS2Active').textContent=state.ps2Queue.filter(j=>['PREPARING','CONVERTING','WRITING','VERIFYING'].includes(j.state)).length;const list=$('ps2QueueList');list.classList.toggle('empty',!state.ps2Queue.length);list.innerHTML=state.ps2Queue.length?state.ps2Queue.slice().reverse().map(item=>{const p=item.progress||{};return`<article class="queue-item"><div class="queue-top"><div><p class="eyebrow">${labelState(item.state)} · ${escapeHTML(item.usb_id)}</p><h3>${escapeHTML(item.game.title)}</h3></div><strong>${(p.percentage||0).toFixed(1)}%</strong></div><div class="progress"><i style="width:${Math.min(100,p.percentage||0)}%"></i></div><div class="queue-details"><span>${formatBytes(p.bytes)} / ${formatBytes(p.total)}</span><span>${formatBytes(p.speed)}/s · ETA ${formatTime(p.eta_seconds)}</span><span>${escapeHTML(p.current_file||item.state)}</span></div>${item.error?`<p class="status failed">${escapeHTML(item.error)}</p>`:''}<div class="queue-actions">${!['COMPLETED','FAILED','CANCELLED'].includes(item.state)?`<button class="button ghost ps2-queue-action" data-action="cancel" data-id="${attr(item.id)}">Cancel</button>`:''}${['FAILED','CANCELLED','PAUSED'].includes(item.state)?`<button class="button ghost ps2-queue-action" data-action="retry" data-id="${attr(item.id)}">Retry</button>`:''}</div></article>`}).join(''):'The PS2 queue is empty.';document.querySelectorAll('.ps2-queue-action').forEach(b=>b.onclick=async()=>{try{await api(`/api/ps2/queue/${encodeURIComponent(b.dataset.id)}/${b.dataset.action}`,{method:'POST'});await loadPS2Queue()}catch(error){toast(error.message,'error')}})}
const loadPS2FPKGQueue=singleflight(async()=>{try{state.ps2FPKGQueue=asArray(await api('/api/ps2/fpkg/queue'));renderPS2FPKGQueue()}catch(error){toast(error.message,'error')}});
function renderPS2FPKGQueue(){const list=$('ps2FPKGQueueList');list.classList.toggle('empty',!state.ps2FPKGQueue.length);list.innerHTML=state.ps2FPKGQueue.length?state.ps2FPKGQueue.slice().reverse().map(item=>{const p=item.progress||{};return`<article class="queue-item"><div class="queue-top"><div><p class="eyebrow">PS2 → PS4 FPKG · ${labelState(item.state)}</p><h3>${escapeHTML(item.game.title)}</h3></div><strong>${(p.percentage||0).toFixed(0)}%</strong></div><div class="progress"><i style="width:${Math.min(100,p.percentage||0)}%"></i></div><div class="queue-details"><span>${escapeHTML(item.game.id||'serial unknown')}</span><span>${escapeHTML(p.current_file||item.state)}</span><span>${item.output_path?escapeHTML(item.output_path):'PS4 package library'}</span></div>${item.error?`<p class="status failed">${escapeHTML(item.error)}</p>`:''}<div class="queue-actions">${!['COMPLETED','FAILED','CANCELLED'].includes(item.state)?`<button class="button ghost ps2-fpkg-action" data-action="cancel" data-id="${attr(item.id)}">Cancel</button>`:''}${['FAILED','CANCELLED'].includes(item.state)?`<button class="button ghost ps2-fpkg-action" data-action="retry" data-id="${attr(item.id)}">Retry</button>`:''}</div></article>`}).join(''):'The PS2 FPKG queue is empty.';document.querySelectorAll('.ps2-fpkg-action').forEach(button=>button.onclick=async()=>{try{await api(`/api/ps2/fpkg/queue/${encodeURIComponent(button.dataset.id)}/${button.dataset.action}`,{method:'POST'});await loadPS2FPKGQueue()}catch(error){toast(error.message,'error')}})}
async function loadGames(){try{state.games=asArray(await api('/api/local-games'));$('statGames').textContent=state.games.length;renderGames()}catch(error){$('gameGrid').innerHTML=`<div class="empty">${escapeHTML(error.message)}</div>`;toast(error.message,'error')}}
function displayedGames(){let games=state.games.filter(g=>{const q=state.search.toLowerCase();const matches=!q||g.title.toLowerCase().includes(q)||(g.id||'').toLowerCase().includes(q);if(!matches)return false;if(state.filter==='installed')return g.installed;if(state.filter==='missing')return !g.installed;if(state.filter==='queued')return state.queue.some(t=>t.game.id===g.id&&!['COMPLETED','FAILED','CANCELLED'].includes(t.state));return true});return games.sort((a,b)=>state.sort==='size'?b.size-a.size:a.title.localeCompare(b.title))}
function renderGames(){const list=displayedGames();$('gameGrid').classList.toggle('empty',!list.length);$('gameGrid').innerHTML=list.length?list.map(game=>{const id=publicID(game),selected=state.selected.has(id),status=queueState(game);return`<article class="game-card ps3-game-card ${selected?'selected':''}" role="button" tabindex="0" aria-pressed="${selected}" aria-label="${attr(`${selected?'Deselect':'Select'} ${game.title}`)}" data-game="${attr(id)}"><div class="cover">${game.icon_url?`<img loading="lazy" src="${attr(game.icon_url)}" alt="">`:`<span class="placeholder">PS3</span>`}</div><div class="game-body"><h3 class="game-title" title="${attr(game.title)}">${escapeHTML(game.title)}</h3><div class="game-meta"><span>${escapeHTML(game.id||'ID unknown')}</span><span>${formatBytes(game.size)}</span></div><span class="status ${status.toLowerCase()}">${labelState(status)}</span></div></article>`}).join(''):'No games match this view.';bindGameCards('.ps3-game-card',state.selected,renderGames);renderSelection()}
function publicID(game){return game.library_id||game.id||game.title.toLowerCase().replace(/[^a-z0-9]/g,'')}
function queueState(game){const item=[...state.queue].reverse().find(t=>publicID(t.game)===publicID(game));if(item)return item.state==='WAITING'?'QUEUED':item.state;return game.installed?'INSTALLED':'NOT_INSTALLED'}
function labelState(value){return({NOT_INSTALLED:'+ NOT INSTALLED',INSTALLED:'✓ INSTALLED',OPL_READY:'✓ OPL READY',ID_UNKNOWN:'! ID UNKNOWN',QUEUED:'◷ QUEUED',WAITING:'◷ WAITING',STARTING:'→ STARTING',PREPARING:'→ PREPARING',VALIDATING:'→ VALIDATING',EXTRACTING:'⇣ EXTRACTING TEMPLATE',IMPORTING:'→ IMPORTING ISO',PATCHING:'◇ PATCHING TEMPLATE',BUILDING:'⚙ BUILDING PKG',INSTALL_STARTED:'INSTALL STARTED',SERVING:'↗ SERVING PKG',REQUESTING_INSTALL:'→ STARTING INSTALL',DOWNLOADING:'↓ PS4 DOWNLOADING',CONVERTING:'↻ CONVERTING',WRITING:'↥ WRITING',TRANSFERRING:'↥ TRANSFERRING',VERIFYING:'◇ VERIFYING',COMPLETED:'✓ COMPLETED',FAILED:'! FAILED',CANCELLED:'× CANCELLED',PAUSED:'Ⅱ PAUSED'})[value]||value}
function transferDirection(item,platform){return item.direction==='download'?`↓ PULL FROM ${platform}`:`↑ SEND TO ${platform}`}
function transferState(item){return item.direction==='download'&&item.state==='TRANSFERRING'?'↓ DOWNLOADING':labelState(item.state)}
function transferAmount(item){return item.total_bytes>0?`${formatBytes(item.bytes_transferred)} / ${formatBytes(item.total_bytes)}`:`${formatBytes(item.bytes_transferred)} transferred`}
function renderSelection(){let size=0;state.games.forEach(g=>{if(state.selected.has(publicID(g)))size+=g.size});$('selectionCount').textContent=`${state.selected.size} game${state.selected.size===1?'':'s'} selected`;$('selectionSize').textContent=formatBytes(size);$('installSelected').disabled=!state.selected.size||!state.console}
$('gameSearch').addEventListener('input',e=>{state.search=e.target.value;renderGames()});$('gameFilter').addEventListener('change',e=>{state.filter=e.target.value;renderGames()});$('gameSort').addEventListener('change',e=>{state.sort=e.target.value;renderGames()});
$('selectAll').onclick=()=>{displayedGames().forEach(g=>state.selected.add(publicID(g)));renderGames()};$('selectMissing').onclick=()=>{state.selected.clear();state.games.filter(g=>!g.installed).forEach(g=>state.selected.add(publicID(g)));renderGames()};$('selectNone').onclick=()=>{state.selected.clear();renderGames()};
$('installSelected').onclick=async()=>{try{await api('/api/queue',{method:'POST',body:JSON.stringify({console_id:state.console,game_ids:[...state.selected]})});toast(`${state.selected.size} games added to the queue`,'success');state.selected.clear();await loadQueue();renderGames();showView('queue')}catch(error){toast(error.message,'error')}};
async function loadConsoles(){state.consoles=asArray(await api('/api/consoles'));$('statConsoles').textContent=state.consoles.length;renderConsoles()}
async function showInstalledGames(platform,id){const target={ps3:'installedGames',ps4:'ps4InstalledGames',ps5:'ps5InstalledGames'}[platform];const endpoint={ps3:`/api/consoles/${encodeURIComponent(id)}/games`,ps4:`/api/ps4/consoles/${encodeURIComponent(id)}/games`,ps5:`/api/ps5/consoles/${encodeURIComponent(id)}/games`}[platform];const pull={ps3:'/api/pull',ps4:'/api/ps4/pull',ps5:'/api/ps5/pull'}[platform];const queueView={ps3:'queue',ps4:'ps4queue',ps5:'ps5queue'}[platform];const el=$(target);el.innerHTML='<div class="loading">Loading installed games…</div>';try{const games=asArray(await api(endpoint));el.innerHTML=`<div class="panel-head"><div><p class="eyebrow">${platform.toUpperCase()} · ${id}</p><h3>Installed games (${games.length})</h3></div></div>`+(games.length?`<div class="installed-list">${games.map(g=>`<div class="installed-row"><span><strong>${escapeHTML(g.title)}</strong><small>${escapeHTML(g.id||g.remote_path||'')}</small></span><button class="button ghost pull-game" data-platform="${platform}" data-endpoint="${pull}" data-id="${attr(platform==='ps5'?g.remote_path:(g.id||g.title))}">Pull to local</button></div>`).join('')}</div>`:'<p>No installed games found.</p>');el.querySelectorAll('.pull-game').forEach(button=>button.onclick=async()=>{button.disabled=true;button.textContent='Queuing…';try{await api(button.dataset.endpoint,{method:'POST',body:JSON.stringify({console_id:id,game_ids:[button.dataset.id]})});if(platform==='ps3')await loadQueue();if(platform==='ps4')await loadPS4Queue();if(platform==='ps5')await loadPS5Queue();toast('Game pull started','success');showView(queueView)}catch(error){toast(error.message,'error')}finally{button.disabled=false;button.textContent='Pull to local'}})}catch(error){el.innerHTML=`<p class="status failed">${escapeHTML(error.message)}</p>`}}
function renderConsoles(){const el=$('consoleGrid');el.classList.toggle('empty',!state.consoles.length);el.innerHTML=state.consoles.length?state.consoles.map(c=>`<article class="console-card ${state.console===c.id?'selected':''}"><p class="eyebrow">PLAYSTATION 3</p><h3>${escapeHTML(c.ip)}</h3><p><span class="online">● FTP online</span> · ${c.game_count} games found</p><div class="console-actions"><button class="button ${state.console===c.id?'ghost':'primary'} select-console" data-id="${attr(c.id)}">${state.console===c.id?'Selected':'Select console'}</button><button class="button ghost refresh-console" data-id="${attr(c.id)}">↻ Refresh games</button><button class="button ghost installed-console" data-id="${attr(c.id)}">View installed</button></div></article>`).join(''):'No consoles discovered yet.';document.querySelectorAll('.select-console').forEach(button=>button.onclick=()=>selectConsole(button.dataset.id));document.querySelectorAll('.refresh-console').forEach(button=>button.onclick=()=>refreshConsole(button.dataset.id,button));document.querySelectorAll('.installed-console').forEach(button=>button.onclick=()=>showInstalledGames('ps3',button.dataset.id))}
async function selectConsole(id){state.console=id;renderConsoles();toast(`Loading games from ${id}…`);try{state.games=asArray(await api(`/api/compare/${encodeURIComponent(id)}`));$('statInstalled').textContent=state.games.filter(g=>g.installed).length;renderGames();renderSelection();toast(`${id} selected`,'success');showView('games')}catch(error){toast(error.message,'error')}}
async function refreshConsole(id,button){const original=button?.textContent;if(button){button.disabled=true;button.textContent='Refreshing…'}try{const result=await api(`/api/consoles/${encodeURIComponent(id)}/rescan`,{method:'POST'});await loadConsoles();if(state.console===id){state.games=asArray(result.games);$('statInstalled').textContent=state.games.filter(g=>g.installed).length;renderGames();renderSelection()}toast(`${id} refreshed — ${result.console.game_count} games found`,'success')}catch(error){toast(error.message,'error')}finally{if(button){button.disabled=false;button.textContent=original}}}
$('directForm').onsubmit=async event=>{event.preventDefault();const button=$('directButton');button.disabled=true;button.textContent='Connecting…';try{const console=await api('/api/consoles',{method:'POST',body:JSON.stringify({ip:$('directIP').value})});await loadConsoles();toast(`${console.ip} added`,'success');await selectConsole(console.id)}catch(error){toast(error.message,'error')}finally{button.disabled=false;button.textContent='Add PS3 by IP'}};
$('scanForm').onsubmit=async event=>{event.preventDefault();const button=$('scanButton');button.disabled=true;button.textContent='Scanning…';$('scanResult').textContent='Checking FTP endpoints and PS3 filesystem markers…';try{const found=asArray(await api('/api/scan',{method:'POST',body:JSON.stringify({cidr:$('cidr').value})}));await loadConsoles();$('scanResult').textContent=found.length?`Found ${found.length} PS3 console${found.length===1?'':'s'}.`:'No PS3 console found in that network.';if(found.length===1)await selectConsole(found[0].id)}catch(error){$('scanResult').textContent=error.message;toast(error.message,'error')}finally{button.disabled=false;button.textContent='Scan network'}};
const loadQueue=singleflight(async()=>{try{state.queue=asArray(await api('/api/queue'));renderQueue();renderGames()}catch(error){toast(error.message,'error')}});
function renderQueue(){const active=state.queue.filter(q=>!['COMPLETED','FAILED','CANCELLED'].includes(q.state));$('queueBadge').textContent=active.length;$('statQueue').textContent=active.length;const list=$('queueList');list.classList.toggle('empty',!state.queue.length);list.innerHTML=state.queue.length?state.queue.slice().reverse().map(item=>`<article class="queue-item"><div class="queue-top"><div><p class="eyebrow">${transferDirection(item,'PS3')} · ${transferState(item)}</p><h3>${escapeHTML(item.game.title)}</h3></div><strong>${(item.percentage||0).toFixed(1)}%</strong></div><div class="progress"><i style="width:${Math.min(100,item.percentage||0)}%"></i></div><div class="queue-details"><span>${transferAmount(item)}</span><span>${formatBytes(item.speed)}/s · ETA ${formatTime(item.eta_seconds)}</span><span>${escapeHTML(item.current_file||'Waiting')}</span></div>${item.error?`<p class="status failed">${escapeHTML(item.error)}</p>`:''}<div class="queue-actions">${['WAITING','STARTING','TRANSFERRING','VERIFYING'].includes(item.state)?`<button class="button ghost queue-action" data-action="cancel" data-id="${attr(item.id)}">Cancel</button>`:''}${['FAILED','CANCELLED'].includes(item.state)?`<button class="button ghost queue-action" data-action="retry" data-id="${attr(item.id)}">Retry</button>`:''}</div></article>`).join(''):'Your queue is empty.';$('recentQueue').innerHTML=state.queue.length?state.queue.slice(-4).reverse().map(q=>`<div class="queue-details"><strong>${escapeHTML(q.game.title)}</strong><span class="status ${q.state.toLowerCase()}">${labelState(q.state)}</span></div>`).join(''):'No transfers yet. Choose games to begin.';document.querySelectorAll('.queue-action').forEach(b=>b.onclick=async()=>{try{await api(`/api/queue/${encodeURIComponent(b.dataset.id)}/${b.dataset.action}`,{method:'POST'});await loadQueue()}catch(error){toast(error.message,'error')}})}
$('pauseQueue').onclick=()=>api('/api/queue/pause',{method:'POST'}).then(()=>toast('Queue paused after the active game')).catch(e=>toast(e.message,'error'));
$('resumeQueue').onclick=()=>api('/api/queue/resume',{method:'POST'}).then(()=>toast('Queue resumed','success')).catch(e=>toast(e.message,'error'));
$('clearPS2Queue').onclick=()=>api('/api/ps2/queue/completed',{method:'DELETE'}).then(()=>Promise.all([loadPS2Queue(),loadPS2FPKGQueue()])).catch(e=>toast(e.message,'error'));
$('clearQueue').onclick=()=>api('/api/queue/completed',{method:'DELETE'}).then(loadQueue).catch(e=>toast(e.message,'error'));
const fpkgiFeeds=[['games','/fpkgi/ps4/games.json'],['updates','/fpkgi/ps4/updates.json'],['DLC','/fpkgi/ps4/dlc.json'],['PS5','/fpkgi/ps5/ps5.json']];
function renderFPKGiURLs(status){const target=$('fpkgiLiveURLs');if(!target)return;if(!status.configured){target.innerHTML=`<span class="status failed">${escapeHTML(status.configuration_error||'PS3MGR_PS4_ADVERTISE_URL is not configured.')} FPKGi lists need it for their download links.</span>`;return}const base=String(status.advertise_url||'').replace(/\/+$/,'');const urls=Object.fromEntries(fpkgiFeeds.map(([name,path])=>[name,base+path]));target.innerHTML=fpkgiFeeds.map(([name])=>`<div class="fpkgi-url"><span><strong>${escapeHTML(name)}</strong> <code>${escapeHTML(urls[name])}</code></span><a class="text-button" href="${escapeHTML(urls[name])}" target="_blank" rel="noopener">Open ↗</a></div>`).join('')+'<div><button id="fpkgiCopyConfig" class="text-button">Copy CONTENT_URLS for config.json</button></div>';$('fpkgiCopyConfig').addEventListener('click',()=>copyText(`"CONTENT_URLS": ${JSON.stringify(urls,null,2)}`,'CONTENT_URLS copied'))}
async function loadFPKGiStatus(){try{renderFPKGiURLs(await api('/api/ps4/content/status'))}catch(error){const target=$('fpkgiLiveURLs');if(target)target.innerHTML=`<span class="status failed">${escapeHTML(error.message)}</span>`}}
async function copyText(text,message){try{await navigator.clipboard.writeText(text);toast(message,'success')}catch{window.prompt('Copy this text:',text)}}
async function downloadFPKGi(url,filename){try{const response=await fetch(url);if(!response.ok){let body={};try{body=await response.json()}catch{}throw new Error(body.error||`Export failed (${response.status})`)}const blob=await response.blob();const link=document.createElement('a');link.href=URL.createObjectURL(blob);link.download=filename;document.body.append(link);link.click();link.remove();setTimeout(()=>URL.revokeObjectURL(link.href),1000);toast(`Exported ${filename}`,'success')}catch(error){toast(error.message,'error')}}
document.addEventListener('click',event=>{const trigger=event.target.closest('[data-fpkgi-export]');if(!trigger)return;event.preventDefault();downloadFPKGi(trigger.dataset.fpkgiExport,trigger.dataset.fpkgiFile||'fpkgi.json')});
async function loadPS4Games(){try{state.ps4Games=asArray(await api('/api/ps4/games'));$('statPS4Games').textContent=state.ps4Games.length;const status=await api('/api/ps4/content/status');state.ps4RPIPort=status.rpi_port||12800;const listener=status.running?`Package server listening on ${escapeHTML(status.listen)}.`:`<span class="status failed">Package server is not listening on ${escapeHTML(status.listen)}.</span>`;$('ps4ContentStatus').innerHTML=status.configured?`${listener} PS4 download URL: <strong>${escapeHTML(status.advertise_url)}</strong>`:`${listener}<br><span class="status failed">${escapeHTML(status.configuration_error||'PS3MGR_PS4_ADVERTISE_URL is not configured.')} Browsing works, but installs cannot start.</span>`;renderPS4Games()}catch(error){$('ps4GameGrid').innerHTML=`<div class="empty">${escapeHTML(error.message)}</div>`;toast(error.message,'error')}}
async function loadPS4CoverStatus(){const el=$('ps4CoverStatus');try{const status=await api('/api/ps4/covers/status'),path=escapeHTML(status.cache_dir||'covers/');if(status.error){el.innerHTML=`<strong>PS4 cover cache unavailable:</strong> <code>${path}</code><br><span class="status failed">${escapeHTML(status.error)}</span>`;return}el.innerHTML=`<strong>Local PS4 covers ready:</strong> <code>${path}</code> inside the container · ${status.images||0} cached image${status.images===1?'':'s'}. Embedded PKG icons are extracted once; manual CUSA images are reused first.`}catch(error){el.innerHTML=`<strong>PS4 cover status failed:</strong> <span class="status failed">${escapeHTML(error.message)}</span>`}}
const ps4FormatRanks={'pkg-game':0,'pkg-patch':2,'pkg-dlc':3,'pkg-license':4},ps4FormatRoles={'pkg-game':'Base game','pkg-patch':'Patch','pkg-dlc':'DLC','pkg-license':'License'},ps4FormatKinds={'pkg-game':'base','pkg-patch':'patch','pkg-dlc':'dlc','pkg-license':'license'};
const ps4FormatRank=format=>ps4FormatRanks[format]??1,ps4FormatRole=format=>ps4FormatRoles[format]||'Package';
// Remote Package Installer reports installs per title ID, and a patch or DLC
// carries its base game's CUSA, so one CUSA is one group. A package without a
// title ID cannot be attributed to a game and stands alone under its own ID.
const ps4GroupKey=pkg=>(pkg.title_id||'').toUpperCase()||`pkg:${pkg.id}`;
const ps4Version=value=>value?`v${String(value).replace(/^0(?=\d)/,'')}`:'';
function ps4Groups(){
  const order=[],byKey=new Map();
  state.ps4Games.forEach(pkg=>{
    const key=ps4GroupKey(pkg);
    let group=byKey.get(key);
    if(!group){group={key,domID:`ps4-packages-${key.replace(/[^A-Za-z0-9]+/g,'-')}`,titleID:pkg.title_id||'',packages:[],size:0};byKey.set(key,group);order.push(group)}
    group.packages.push(pkg);group.size+=pkg.size||0;
  });
  order.forEach(group=>{
    group.packages.sort((a,b)=>ps4FormatRank(a.format)-ps4FormatRank(b.format)||a.title.localeCompare(b.title));
    group.base=group.packages.find(pkg=>pkg.format==='pkg-game');
    const lead=group.base||group.packages[0];
    group.title=lead.title;group.region=lead.region||'';
    group.coverURL=(group.base&&group.base.cover_url)||(group.packages.find(pkg=>pkg.cover_url)||{}).cover_url||'';
    // title_installed answers "is this CUSA on the console", so a group whose
    // base PKG is missing from the library still knows the title's state.
    group.installed=group.packages.some(pkg=>pkg.title_installed||pkg.installed);
    group.patchVersion=group.packages.filter(pkg=>pkg.format==='pkg-patch').map(pkg=>pkg.version||'').sort().pop()||'';
    group.counts={base:0,patch:0,dlc:0,license:0,other:0};
    group.packages.forEach(pkg=>group.counts[ps4FormatKinds[pkg.format]||'other']++);
  });
  return order;
}
function ps4GroupMatches(group,q){
  if(!q)return true;
  if(group.title.toLowerCase().includes(q)||group.titleID.toLowerCase().includes(q))return true;
  return group.packages.some(pkg=>pkg.title.toLowerCase().includes(q)||(pkg.content_id||'').toLowerCase().includes(q)||asArray(pkg.parts).some(part=>part.name.toLowerCase().includes(q)));
}
function ps4Queued(pkg){return state.ps4Queue.some(job=>job.package&&job.package.id===pkg.id&&!['COMPLETED','FAILED','CANCELLED'].includes(job.state))}
function displayedPS4Groups(){const q=state.ps4Search.toLowerCase();return ps4Groups().filter(group=>{if(!ps4GroupMatches(group,q))return false;if(state.ps4Filter==='installed')return group.installed;if(state.ps4Filter==='missing')return !group.installed;if(state.ps4Filter==='queued')return group.packages.some(ps4Queued);return true}).sort((a,b)=>state.ps4Sort==='size'?b.size-a.size:a.title.localeCompare(b.title))}
// A patch or DLC has no install state of its own: RPI only answers at title
// level, so outside the queue they report nothing rather than a false miss.
function ps4PackageState(pkg){const item=[...state.ps4Queue].reverse().find(job=>job.package&&job.package.id===pkg.id);if(item)return item.state==='WAITING'?'QUEUED':item.state;if(pkg.format==='pkg-game')return pkg.installed?'INSTALLED':'NOT_INSTALLED';return ''}
function ps4GroupState(group){const active=group.packages.map(ps4PackageState).find(value=>value&&!['INSTALLED','NOT_INSTALLED'].includes(value));return active||(group.installed?'INSTALLED':'NOT_INSTALLED')}
function ps4GroupBadges(group){
  const suffix=count=>count>1?` ×${count}`:'',badges=[];
  if(group.counts.base)badges.push(['base',`BASE${suffix(group.counts.base)}`]);
  if(group.counts.patch)badges.push(['patch',`PATCH${ps4Version(group.patchVersion)?' '+ps4Version(group.patchVersion):''}${suffix(group.counts.patch)}`]);
  if(group.counts.dlc)badges.push(['dlc',`DLC${suffix(group.counts.dlc)}`]);
  if(group.counts.license)badges.push(['license',`LIC${suffix(group.counts.license)}`]);
  if(group.counts.other)badges.push(['other',`PKG${suffix(group.counts.other)}`]);
  return badges.map(([kind,label])=>`<span class="pkg-badge ${kind}">${escapeHTML(label)}</span>`).join('');
}
function ps4PackageRow(pkg){
  const parts=asArray(pkg.parts),file=parts.length?parts[0].name:pkg.title,status=ps4PackageState(pkg);
  const role=ps4FormatRole(pkg.format)+(pkg.format==='pkg-patch'&&pkg.version?` ${ps4Version(pkg.version)}`:'');
  return `<label class="pkg-row"><input type="checkbox" class="ps4-pkg-toggle" data-package="${attr(pkg.id)}"${state.ps4Selected.has(pkg.id)?' checked':''}><span class="pkg-row-text"><span class="pkg-row-name">${escapeHTML(role)}</span><span class="pkg-row-file" title="${attr(file)}">${escapeHTML(file)}</span></span><span class="pkg-row-size">${formatBytes(pkg.size)}${parts.length>1?` · ${parts.length} parts`:''}</span><span class="status ${status?status.toLowerCase():'unknown'}">${status?labelState(status):'—'}</span></label>`;
}
function renderPS4Games(){
  const groups=displayedPS4Groups(),grid=$('ps4GameGrid');
  grid.classList.toggle('empty',!groups.length);
  grid.innerHTML=groups.length?groups.map(group=>{
    const ids=group.packages.map(pkg=>pkg.id),chosen=ids.filter(id=>state.ps4Selected.has(id)).length;
    const all=chosen===ids.length,partial=chosen>0&&!all,expanded=state.ps4Expanded.has(group.key),status=ps4GroupState(group);
    const count=`${ids.length} package${ids.length===1?'':'s'}`;
    return `<article class="game-card ps4-group-card${all?' selected':''}${partial?' partial':''}${expanded?' expanded':''}"><div class="cover ps4-group-toggle" data-group="${attr(group.key)}">${group.coverURL?`<img loading="lazy" src="${attr(group.coverURL)}" alt="">`:`<span class="placeholder">PS4</span>`}</div><div class="game-body"><div class="group-head ps4-group-toggle" role="button" tabindex="0" aria-pressed="${all}" aria-label="${attr(`${all?'Deselect':'Select'} all ${count} of ${group.title}`)}" data-group="${attr(group.key)}"><h3 class="game-title" title="${attr(group.title)}">${escapeHTML(group.title)}</h3><div class="game-meta"><span>${escapeHTML(group.titleID||'CUSA unknown')}${group.region?` · ${escapeHTML(group.region)}`:''}</span><span>${formatBytes(group.size)}</span></div><div class="pkg-badges">${ps4GroupBadges(group)}</div><span class="status ${status.toLowerCase()}">${labelState(status)}</span></div><button type="button" class="pkg-expand" aria-expanded="${expanded}" aria-controls="${attr(group.domID)}" data-group="${attr(group.key)}">${expanded?'▾':'▸'} ${count}${chosen?` · ${chosen} selected`:''}</button><div class="pkg-list" id="${attr(group.domID)}"${expanded?'':' hidden'}>${group.packages.map(ps4PackageRow).join('')}</div></div></article>`;
  }).join(''):'No PS4 packages match this view.';
  bindPS4GroupCards();renderPS4Selection();
}
function togglePS4Group(key){const group=ps4Groups().find(item=>item.key===key);if(!group)return;const ids=group.packages.map(pkg=>pkg.id),all=ids.every(id=>state.ps4Selected.has(id));ids.forEach(id=>all?state.ps4Selected.delete(id):state.ps4Selected.add(id));renderPS4Games()}
function bindPS4GroupCards(){
  document.querySelectorAll('#ps4GameGrid .ps4-group-toggle').forEach(element=>{const toggle=()=>togglePS4Group(element.dataset.group);element.onclick=toggle;element.onkeydown=event=>{if(event.key==='Enter'||event.key===' '){event.preventDefault();toggle()}}});
  document.querySelectorAll('#ps4GameGrid .pkg-expand').forEach(button=>button.onclick=()=>{const key=button.dataset.group;state.ps4Expanded.has(key)?state.ps4Expanded.delete(key):state.ps4Expanded.add(key);renderPS4Games()});
  document.querySelectorAll('#ps4GameGrid .ps4-pkg-toggle').forEach(input=>input.onchange=()=>{input.checked?state.ps4Selected.add(input.dataset.package):state.ps4Selected.delete(input.dataset.package);renderPS4Games()});
}
function renderPS4Selection(){const titles=new Set();let size=0;state.ps4Games.forEach(pkg=>{if(state.ps4Selected.has(pkg.id)){size+=pkg.size||0;titles.add(ps4GroupKey(pkg))}});const count=state.ps4Selected.size;$('ps4SelectionCount').textContent=`${count} package${count===1?'':'s'} selected${titles.size?` · ${titles.size} title${titles.size===1?'':'s'}`:''}`;$('ps4SelectionSize').textContent=formatBytes(size);$('ps4InstallSelected').disabled=!count||!state.ps4Console}
$('ps4GameSearch').oninput=e=>{state.ps4Search=e.target.value;renderPS4Games()};$('ps4GameFilter').onchange=e=>{state.ps4Filter=e.target.value;renderPS4Games()};$('ps4GameSort').onchange=e=>{state.ps4Sort=e.target.value;renderPS4Games()};$('ps4SelectAll').onclick=()=>{displayedPS4Groups().forEach(group=>group.packages.forEach(pkg=>state.ps4Selected.add(pkg.id)));renderPS4Games()};$('ps4SelectMissing').onclick=()=>{state.ps4Selected.clear();ps4Groups().filter(group=>!group.installed).forEach(group=>group.packages.forEach(pkg=>state.ps4Selected.add(pkg.id)));renderPS4Games()};$('ps4SelectNone').onclick=()=>{state.ps4Selected.clear();renderPS4Games()};
$('ps4InstallSelected').onclick=async()=>{try{const count=state.ps4Selected.size;await api('/api/ps4/queue',{method:'POST',body:JSON.stringify({console_id:state.ps4Console,package_ids:[...state.ps4Selected]})});state.ps4Selected.clear();await loadPS4Queue();renderPS4Games();toast(`${count} PS4 packages added to the PS4 queue`,'success');showView('ps4queue')}catch(error){toast(error.message,'error')}};
async function loadPS4Consoles(){try{state.ps4Consoles=asArray(await api('/api/ps4/consoles'));$('statPS4Consoles').textContent=state.ps4Consoles.length;renderPS4Consoles()}catch(error){toast(error.message,'error')}}
function ps4StorageLine(c){if(c.storage_total>0){const used=Math.max(0,c.storage_total-c.storage_free);const pct=Math.min(100,Math.round(used/c.storage_total*100));return`<p class="storage-line">${formatBytes(c.storage_free)} free of ${formatBytes(c.storage_total)}</p><div class="progress storage-bar"><i style="width:${pct}%"></i></div>`}if(c.storage_free>0){return`<p class="storage-line">${formatBytes(c.storage_free)} free</p>`}return''}
function renderPS4Consoles(){const el=$('ps4ConsoleGrid');el.classList.toggle('empty',!state.ps4Consoles.length);el.innerHTML=state.ps4Consoles.length?state.ps4Consoles.map(c=>`<article class="console-card ${state.ps4Console===c.id?'selected':''}"><p class="eyebrow">PLAYSTATION 4 / RPI + FTP</p><h3>${escapeHTML(c.ip)}:${c.api_port||12800}</h3><p><span class="online">● Remote Package Installer online</span></p>${ps4StorageLine(c)}<div class="console-actions"><button class="button ${state.ps4Console===c.id?'ghost':'primary'} select-ps4-console" data-id="${attr(c.id)}">${state.ps4Console===c.id?'Selected':'Select console'}</button><button class="button ghost refresh-ps4-console" data-id="${attr(c.id)}">↻ Check packages</button><button class="button ghost installed-ps4-console" data-id="${attr(c.id)}">View installed</button></div></article>`).join(''):'No PS4 consoles discovered yet.';document.querySelectorAll('.select-ps4-console').forEach(button=>button.onclick=()=>selectPS4Console(button.dataset.id));document.querySelectorAll('.refresh-ps4-console').forEach(button=>button.onclick=()=>refreshPS4Console(button.dataset.id,button));document.querySelectorAll('.installed-ps4-console').forEach(button=>button.onclick=()=>showInstalledGames('ps4',button.dataset.id))}
async function selectPS4Console(id){state.ps4Console=id;renderPS4Consoles();renderPS4Selection();toast(`Checking installed titles on ${id}:${state.ps4RPIPort}…`);try{state.ps4Games=asArray(await api(`/api/ps4/compare/${encodeURIComponent(id)}`));$('statPS4Installed').textContent=state.ps4Games.filter(pkg=>pkg.installed).length;renderPS4Games();loadPS4Consoles();toast(`${id}:${state.ps4RPIPort} selected`,'success');showView('ps4games')}catch(error){toast(error.message,'error')}}
async function refreshPS4Console(id,button){const original=button?.textContent;if(button){button.disabled=true;button.textContent='Checking…'}try{const result=await api(`/api/ps4/consoles/${encodeURIComponent(id)}/rescan`,{method:'POST'});await loadPS4Consoles();if(state.ps4Console===id){state.ps4Games=asArray(result.games);$('statPS4Installed').textContent=state.ps4Games.filter(pkg=>pkg.installed).length;renderPS4Games()}toast(`${id}:12800 package status refreshed`,'success')}catch(error){toast(error.message,'error')}finally{if(button){button.disabled=false;button.textContent=original}}}
$('ps4DirectForm').onsubmit=async event=>{event.preventDefault();const button=$('ps4DirectButton');button.disabled=true;button.textContent='Connecting…';try{const console=await api('/api/ps4/consoles',{method:'POST',body:JSON.stringify({ip:$('ps4DirectIP').value})});await loadPS4Consoles();toast(`${console.ip}:12800 added`,'success');await selectPS4Console(console.id)}catch(error){toast(error.message,'error')}finally{button.disabled=false;button.textContent='Add PS4 by IP'}};
$('ps4ScanForm').onsubmit=async event=>{event.preventDefault();const button=$('ps4ScanButton');button.disabled=true;button.textContent='Scanning…';$('ps4ScanResult').textContent='Checking port 12800 and verifying the Remote Package Installer API…';try{const found=asArray(await api('/api/ps4/scan',{method:'POST',body:JSON.stringify({cidr:$('ps4CIDR').value})}));await loadPS4Consoles();$('ps4ScanResult').textContent=found.length?`Found ${found.length} PS4 console${found.length===1?'':'s'}.`:'No PS4 Remote Package Installer found on port 12800.';if(found.length===1)await selectPS4Console(found[0].id)}catch(error){$('ps4ScanResult').textContent=error.message;toast(error.message,'error')}finally{button.disabled=false;button.textContent='Scan for PS4'}};
const loadPS4Queue=singleflight(async()=>{try{const [installs,pulls]=await Promise.all([api('/api/ps4/queue'),api('/api/ps4/pull-queue')]);state.ps4Queue=[...asArray(installs),...asArray(pulls)];renderPS4Queue();renderPS4Games()}catch(error){toast(error.message,'error')}});
function renderPS4Queue(){
  const active=state.ps4Queue.filter(job=>!['COMPLETED','FAILED','CANCELLED'].includes(job.state));
  $('ps4QueueBadge').textContent=active.length;
  $('statPS4Queue').textContent=active.length;
  const list=$('ps4QueueList');
  list.classList.toggle('empty',!state.ps4Queue.length);
  list.innerHTML=state.ps4Queue.length?state.ps4Queue.slice().reverse().map(item=>{
    const isPull=item.direction==='download';
    const canCancel=(isPull?['WAITING','STARTING','TRANSFERRING','VERIFYING']:['WAITING','VALIDATING','SERVING','REQUESTING_INSTALL','DOWNLOADING','PAUSED','VERIFYING']).includes(item.state);
    const canRetry=['FAILED','CANCELLED'].includes(item.state);
    const canPause=!isPull&&item.state==='DOWNLOADING';
    const canResume=!isPull&&item.state==='PAUSED';
    const error=item.error?`<p class="status failed">${escapeHTML(item.error)}</p>`:'';
    const title=isPull?item.game.title:item.package.title;
    const detail=isPull?(item.current_file||item.game.id||item.state):(item.current_file||item.package.title_id||item.state);
    const endpoint=isPull?'/api/ps4/pull-queue':'/api/ps4/queue';
    return `<article class="queue-item"><div class="queue-top"><div><p class="eyebrow">${isPull?`${transferDirection(item,'PS4')} · ${transferState(item)} · FTP :2121`:`${labelState(item.state)} · PS4 RPI :${state.ps4RPIPort}`}</p><h3>${escapeHTML(title)}</h3></div><strong>${(item.percentage||0).toFixed(1)}%</strong></div><div class="progress"><i style="width:${Math.min(100,item.percentage||0)}%"></i></div><div class="queue-details"><span>${isPull?transferAmount(item):`${formatBytes(item.bytes_transferred)} / ${formatBytes(item.total_bytes)}`}</span><span>${formatBytes(item.speed)}/s · ETA ${formatTime(item.eta_seconds)}</span><span>${escapeHTML(detail)}</span></div>${error}<div class="queue-actions">${canPause?`<button class="button ghost ps4-queue-action" data-endpoint="${endpoint}" data-action="pause" data-id="${attr(item.id)}">Pause</button>`:''}${canResume?`<button class="button ghost ps4-queue-action" data-endpoint="${endpoint}" data-action="resume" data-id="${attr(item.id)}">Resume</button>`:''}${canCancel?`<button class="button ghost ps4-queue-action" data-endpoint="${endpoint}" data-action="cancel" data-id="${attr(item.id)}">Cancel</button>`:''}${canRetry?`<button class="button ghost ps4-queue-action" data-endpoint="${endpoint}" data-action="retry" data-id="${attr(item.id)}">Retry</button>`:''}</div></article>`;
  }).join(''):'The PS4 queue is empty.';
  document.querySelectorAll('.ps4-queue-action').forEach(button=>{
    button.onclick=async()=>{
      try{
        await api(`${button.dataset.endpoint}/${encodeURIComponent(button.dataset.id)}/${button.dataset.action}`,{method:'POST'});
        await loadPS4Queue();
      }catch(error){toast(error.message,'error')}
    };
  });
}
$('pausePS4Queue').onclick=()=>api('/api/ps4/queue/pause',{method:'POST'}).then(()=>toast('PS4 queue paused after the active package')).catch(error=>toast(error.message,'error'));$('resumePS4Queue').onclick=()=>api('/api/ps4/queue/resume',{method:'POST'}).then(()=>toast('PS4 queue resumed','success')).catch(error=>toast(error.message,'error'));$('clearPS4Queue').onclick=()=>api('/api/ps4/queue/completed',{method:'DELETE'}).then(loadPS4Queue).catch(error=>toast(error.message,'error'));
let ps5LibraryRequest=0;
const ps5Formats=new Map();
let ps5Groups=[],ps5LibraryLoaded=false;
function ps5GroupKey(game){
  return game.id?'id:'+game.id.toUpperCase():'title:'+game.title.trim().toLowerCase();
}
function setPS5Games(items){
  ps5LibraryLoaded=true;
  state.ps5Games=asArray(items);
  const groups=new Map();
  for(const game of state.ps5Games){
    const key=ps5GroupKey(game);
    if(!groups.has(key))groups.set(key,{key,variants:[]});
    groups.get(key).variants.push(game);
  }
  ps5Groups=[...groups.values()];
  const selected=new Set();
  for(const {key,variants} of ps5Groups){
    const current=variants.find(g=>state.ps5Selected.has(publicID(g)));
    if(current)selected.add(publicID(current));
    if(!variants.some(g=>publicID(g)===ps5Formats.get(key)))ps5Formats.delete(key);
  }
  state.ps5Selected=selected;
  $('statPS5Games').textContent=ps5Groups.length;
  if(state.ps5Console)$('statPS5Installed').textContent=ps5Groups.filter(group=>group.variants.some(g=>g.installed)).length;
  renderPS5Games();
}
async function loadPS5Games(){
  const request=++ps5LibraryRequest;
  try{
    if(!ps5LibraryLoaded){
      api('/api/ps5/games?cached=1').then(cached=>{
        if(request===ps5LibraryRequest&&!ps5LibraryLoaded&&cached?.length)setPS5Games(cached);
      }).catch(()=>{}); // The full scan below reports library errors.
    }
    const games=await api('/api/ps5/games');
    if(request===ps5LibraryRequest)setPS5Games(games);
  }catch(error){
    if(request!==ps5LibraryRequest)return;
    if(!state.ps5Games.length)$('ps5GameGrid').textContent=error.message;
    toast(error.message,'error');
  }
}
function displayedPS5Games(){
  const q=state.ps5Search.trim().toLowerCase(),list=[];
  for(const group of ps5Groups){
    if(!group.variants.some(g=>!q||g.title.toLowerCase().includes(q)||(g.id||'').toLowerCase().includes(q)))continue;
    const choices=group.variants.filter(g=>{
      if(state.ps5Filter==='installed')return g.installed;
      if(state.ps5Filter==='missing')return !g.installed&&g.state!=='UNKNOWN';
      if(state.ps5Filter==='queued')return state.ps5Queue.some(t=>publicID(t.game)===publicID(g)&&!['COMPLETED','FAILED','CANCELLED'].includes(t.state));
      return true;
    });
    if(!choices.length)continue;
    const game=choices.find(g=>state.ps5Selected.has(publicID(g)))||choices.find(g=>publicID(g)===ps5Formats.get(group.key))||choices[0];
    list.push({...group,choices,game});
  }
  return list.sort((a,b)=>state.ps5Sort==='size'?b.game.size-a.game.size:a.game.title.localeCompare(b.game.title));
}
function choosePS5Game(group,id,select){
  ps5Formats.set(group.key,id);
  for(const game of group.variants)state.ps5Selected.delete(publicID(game));
  if(select)state.ps5Selected.add(id);
}
function ps5QueueState(game){
  const jobs=state.ps5Queue.filter(t=>publicID(t.game)===publicID(game)).sort((a,b)=>b.created_at.localeCompare(a.created_at));
  const item=jobs.find(t=>!['COMPLETED','FAILED','CANCELLED'].includes(t.state))||jobs[0];
  if(item?.game.format==='pkg'&&item.direction!=='download'&&item.state==='COMPLETED')return 'INSTALL_STARTED';
  if(item)return item.state==='WAITING'?'QUEUED':item.state;
  return game.state||'NOT_INSTALLED';
}
function ps5FormatLabel(game){
  const format={folder:'Folder',exfat:'exFAT'}[game.format]||game.format?.toUpperCase()||'Folder';
  return [format,game.version].filter(Boolean).join(' · ');
}
function updatePS5Artwork(cover,game,variants){
  const urls=[...new Set([game,...variants].map(g=>g.icon_url).filter(Boolean))];
  const key=JSON.stringify(urls);
  if(cover.dataset.art===key)return;
  cover.dataset.art=key;
  cover.querySelector('img')?.remove();
  if(!urls.length)return;
  const image=new Image();
  image.alt='';
  image.loading='lazy';
  image.decoding='async';
  image.onload=()=>image.classList.add('ready');
  image.onerror=()=>{
    if(urls.length)image.src=urls.shift();
    else image.remove();
  };
  cover.append(image);
  image.src=urls.shift();
}
function renderPS5Games(){
  const grid=$('ps5GameGrid'),list=displayedPS5Games();
  if(!ps5LibraryLoaded)return;
  grid.classList.toggle('empty',!list.length);
  if(!list.length){
    grid.textContent='No PS5 games match this view.';
    renderPS5Selection();
    return;
  }
  // Keep the cover and format control mounted across queue progress updates.
  const cards=new Map([...grid.querySelectorAll('article')].map(card=>[card.dataset.key,card]));
  if(!cards.size)grid.replaceChildren();
  list.forEach((group,index)=>{
    const {key,game,variants,choices}=group,id=publicID(game),selected=state.ps5Selected.has(id);
    let card=cards.get(key);
    if(!card){
      card=document.createElement('article');
      card.className='game-card ps5-group';
      card.dataset.key=key;
      card.innerHTML=`<div class="ps5-game-card" role="button" tabindex="0"><div class="cover"><span class="placeholder">PS5</span></div><div class="game-body"></div></div><select class="ps5-format"></select>`;
    }
    cards.delete(key);
    if(grid.children[index]!==card)grid.insertBefore(card,grid.children[index]||null);
    const button=card.firstElementChild,picker=card.lastElementChild;
    button.dataset.game=id;
    button.setAttribute('aria-pressed',selected);
    button.setAttribute('aria-label',`${selected?'Deselect':'Select'} ${game.title}, ${ps5FormatLabel(game)}`);
    card.classList.toggle('selected',selected);
    updatePS5Artwork(button.firstElementChild,game,variants);
    const status=ps5QueueState(game);
    const body=`<h3 class="game-title" title="${attr(game.title)}">${escapeHTML(game.title)}</h3>
      <div class="game-meta"><span>${escapeHTML(game.id||'ID unknown')}</span><span>${formatBytes(game.size)}</span></div>
      <div class="game-meta"><span>${choices.length>1?choices.length+' files':escapeHTML(ps5FormatLabel(game))}</span><span>${game.format==='pkg'?'DPIv2 :12800':'FTP :2121'}</span></div>
      <span class="status ${status.toLowerCase()}">${labelState(status)}</span>`;
    if(card.bodyHTML!==body){button.lastElementChild.innerHTML=body;card.bodyHTML=body}
    picker.hidden=choices.length<2;
    if(!picker.hidden){
      picker.setAttribute('aria-label',`Format for ${game.title}`);
      const options=choices.map(g=>`<option value="${attr(publicID(g))}">${escapeHTML(ps5FormatLabel(g))} · ${formatBytes(g.size)}</option>`).join('');
      if(picker.optionsHTML!==options){picker.innerHTML=options;picker.optionsHTML=options}
      picker.value=id;
      picker.onchange=()=>{
        choosePS5Game(group,picker.value,selected);
        renderPS5Games();
      };
    }
  });
  cards.forEach(card=>card.remove());
  bindGameCards('.ps5-game-card',state.ps5Selected,id=>{
    const group=list.find(item=>publicID(item.game)===id);
    choosePS5Game(group,id,state.ps5Selected.has(id));
    renderPS5Games();
  });
  renderPS5Selection();
}
let submittingPS5Conversion=false;
function selectedPS5Folders(){
  return state.ps5Games.filter(game=>game.format==='folder'&&state.ps5Selected.has(publicID(game)));
}
function renderPS5Selection(){
  const selected=state.ps5Selected.size;
  const size=state.ps5Games.reduce((total,g)=>total+(state.ps5Selected.has(publicID(g))?g.size:0),0);
  $('ps5SelectionCount').textContent=`${selected} game${selected===1?'':'s'} selected`;
  $('ps5SelectionSize').textContent=formatBytes(size);
  $('ps5InstallSelected').disabled=!selected||!state.ps5Console;
  const ready=selected>0&&selectedPS5Folders().length===selected;
  $('ps5ConvertFolder').disabled=submittingPS5Conversion||!ready;
  $('ps5ImageFormat').disabled=submittingPS5Conversion;
  $('ps5ConvertStatus').textContent=submittingPS5Conversion?'Queuing…':ready?'':'Select one or more folders to convert.';
}
$('ps5ConvertForm').onsubmit=async event=>{
  event.preventDefault();
  const folders=selectedPS5Folders();
  if(submittingPS5Conversion||!folders.length||folders.length!==state.ps5Selected.size)return;
  submittingPS5Conversion=true;
  renderPS5Selection();
  try{
    const jobs=await api('/api/ps5/convert',{method:'POST',body:JSON.stringify({game_ids:folders.map(g=>g.library_id),format:$('ps5ImageFormat').value})});
    folders.forEach(g=>state.ps5Selected.delete(publicID(g)));
    await loadPS5Queue();
    renderPS5Games();
    toast(`${jobs.length} conversion${jobs.length===1?'':'s'} queued`,'success');
    showView('ps5queue');
  }catch(error){toast(error.message,'error')}
  finally{submittingPS5Conversion=false;renderPS5Selection()}
};
$('ps5GameSearch').oninput=e=>{state.ps5Search=e.target.value;renderPS5Games()};$('ps5GameFilter').onchange=e=>{state.ps5Filter=e.target.value;renderPS5Games()};$('ps5GameSort').onchange=e=>{state.ps5Sort=e.target.value;renderPS5Games()};
$('ps5SelectAll').onclick=()=>{
  for(const group of displayedPS5Games())choosePS5Game(group,publicID(group.game),true);
  renderPS5Games();
};
$('ps5SelectMissing').onclick=()=>{
  const visible=displayedPS5Games();
  state.ps5Selected.clear();
  for(const group of visible){
    const game=[group.game,...group.choices].find(g=>!g.installed&&g.state!=='UNKNOWN');
    if(game)choosePS5Game(group,publicID(game),true);
  }
  renderPS5Games();
};
$('ps5SelectNone').onclick=()=>{state.ps5Selected.clear();renderPS5Games()};
$('ps5InstallSelected').onclick=async()=>{try{const count=state.ps5Selected.size;await api('/api/ps5/queue',{method:'POST',body:JSON.stringify({console_id:state.ps5Console,game_ids:[...state.ps5Selected]})});state.ps5Selected.clear();await loadPS5Queue();renderPS5Games();toast(`${count} PS5 games queued`,'success');showView('ps5queue')}catch(error){toast(error.message,'error')}};
async function loadPS5Consoles(){try{state.ps5Consoles=asArray(await api('/api/ps5/consoles'));$('statPS5Consoles').textContent=state.ps5Consoles.length;renderPS5Consoles()}catch(error){toast(error.message,'error')}}
function renderPS5Consoles(){const el=$('ps5ConsoleGrid');el.classList.toggle('empty',!state.ps5Consoles.length);el.innerHTML=state.ps5Consoles.length?state.ps5Consoles.map(c=>`<article class="console-card ${state.ps5Console===c.id?'selected':''}"><p class="eyebrow">PLAYSTATION 5 / ETAHEN</p><h3>${escapeHTML(c.ip)}:${c.ftp_port||2121}</h3><p><span class="online">● FTP online</span> · ${c.game_count} games in ShadowMountPlus</p><div class="console-actions"><button class="button ${state.ps5Console===c.id?'ghost':'primary'} select-ps5-console" data-id="${attr(c.id)}">${state.ps5Console===c.id?'Selected':'Select console'}</button><button class="button ghost refresh-ps5-console" data-id="${attr(c.id)}">↻ Refresh games</button><button class="button ghost installed-ps5-console" data-id="${attr(c.id)}">View installed</button></div></article>`).join(''):'No PS5 consoles discovered yet.';document.querySelectorAll('.select-ps5-console').forEach(button=>button.onclick=()=>selectPS5Console(button.dataset.id));document.querySelectorAll('.refresh-ps5-console').forEach(button=>button.onclick=()=>refreshPS5Console(button.dataset.id,button));document.querySelectorAll('.installed-ps5-console').forEach(button=>button.onclick=()=>showInstalledGames('ps5',button.dataset.id))}
async function selectPS5Console(id){state.ps5Console=id;renderPS5Consoles();renderPS5Selection();toast(`Loading ShadowMountPlus games from ${id}:2121…`);try{const games=await api(`/api/ps5/compare/${encodeURIComponent(id)}`);if(id!==state.ps5Console)return;ps5LibraryRequest++;setPS5Games(games);toast(`${id}:2121 selected`,'success');showView('ps5games')}catch(error){toast(error.message,'error')}}
async function refreshPS5Console(id,button){const original=button?.textContent;if(button){button.disabled=true;button.textContent='Refreshing…'}try{const result=await api(`/api/ps5/consoles/${encodeURIComponent(id)}/rescan`,{method:'POST'});await loadPS5Consoles();if(state.ps5Console===id){ps5LibraryRequest++;setPS5Games(result.games)}toast(`${id}:2121 refreshed — ${result.console.game_count} games found`,'success')}catch(error){toast(error.message,'error')}finally{if(button){button.disabled=false;button.textContent=original}}}
$('ps5DirectForm').onsubmit=async event=>{event.preventDefault();const button=$('ps5DirectButton');button.disabled=true;button.textContent='Connecting…';try{const console=await api('/api/ps5/consoles',{method:'POST',body:JSON.stringify({ip:$('ps5DirectIP').value})});await loadPS5Consoles();toast(`${console.ip}:2121 added`,'success');await selectPS5Console(console.id)}catch(error){toast(error.message,'error')}finally{button.disabled=false;button.textContent='Add PS5 by IP'}};
$('ps5ScanForm').onsubmit=async event=>{event.preventDefault();const button=$('ps5ScanButton');button.disabled=true;button.textContent='Scanning…';$('ps5ScanResult').textContent='Checking port 2121 and etaHEN filesystem markers…';try{const found=asArray(await api('/api/ps5/scan',{method:'POST',body:JSON.stringify({cidr:$('ps5CIDR').value})}));await loadPS5Consoles();$('ps5ScanResult').textContent=found.length?`Found ${found.length} PS5 console${found.length===1?'':'s'}.`:'No etaHEN PS5 found on port 2121.';if(found.length===1)await selectPS5Console(found[0].id)}catch(error){$('ps5ScanResult').textContent=error.message;toast(error.message,'error')}finally{button.disabled=false;button.textContent='Scan for PS5'}};
const loadPS5Queue=singleflight(async()=>{try{state.ps5Queue=asArray(await api('/api/ps5/queue'));renderPS5Queue();renderPS5Games()}catch(error){toast(error.message,'error')}});
const conversionPhases={preparing:'Preparing files',building:'Building image',finalizing:'Finalizing image'};
function conversionTime(seconds){
  const hours=Math.floor(seconds/3600);
  return hours?`${hours}h ${Math.floor(seconds/60)%60}m ${seconds%60}s`:seconds?formatTime(seconds):'0s';
}
setInterval(()=>{
  for(const elapsed of document.querySelectorAll('#ps5QueueList [data-conversion-start]')){
    const seconds=Math.max(0,Math.floor((performance.now()-Number(elapsed.dataset.conversionStart))/1000));
    elapsed.textContent=conversionTime(seconds);
  }
},1000);
function ps5JobDetails(item){
  if(item.direction==='conversion'){
    const active=item.state==='CONVERTING';
    const status=active?(conversionPhases[item.conversion_phase]||labelState(item.state)):labelState(item.state);
    const seconds=item.elapsed_seconds||0;
    const clock=active?` data-conversion-start="${performance.now()-seconds*1000}"`:'';
    const elapsed=item.started_at?`<span>Elapsed <span${clock}>${conversionTime(seconds)}</span></span>`:'';
    const filename=item.filename?`<span>${escapeHTML(item.filename)}</span>`:'';
    return `<div class="queue-top"><div><p class="eyebrow">Image conversion · ${escapeHTML(item.output_format.toUpperCase())}</p><h3>${escapeHTML(item.game.title)}</h3></div><strong>${status}</strong></div>${elapsed||filename?`<div class="queue-details">${elapsed}${filename}</div>`:''}`;
  }
  const nativeInstall = item.direction!=='download' && item.game.format==='pkg';
  const status = nativeInstall && item.state==='COMPLETED' ? 'INSTALL STARTED' : transferState(item);
  return `<div class="queue-top"><div><p class="eyebrow">${transferDirection(item,'PS5')} · ${status} · ${nativeInstall?'DPIv2 :12800':'FTP :2121'}</p><h3>${escapeHTML(item.game.title)}</h3></div><strong>${(item.percentage||0).toFixed(1)}%</strong></div><div class="progress"><i style="width:${Math.min(100,item.percentage||0)}%"></i></div><div class="queue-details"><span>${transferAmount(item)}</span><span>${formatBytes(item.speed)}/s · ETA ${formatTime(item.eta_seconds)}</span><span>${escapeHTML(item.current_file||'')}</span></div>`;
}
function renderPS5Queue(){const active=state.ps5Queue.filter(q=>!['COMPLETED','FAILED','CANCELLED'].includes(q.state));$('ps5QueueBadge').textContent=active.length;$('statPS5Queue').textContent=active.length;const list=$('ps5QueueList');list.classList.toggle('empty',!state.ps5Queue.length);list.innerHTML=state.ps5Queue.length?state.ps5Queue.slice().reverse().map(item=>`<article class="queue-item">${ps5JobDetails(item)}${item.error?`<p class="status failed">${escapeHTML(item.error)}</p>`:''}<div class="queue-actions">${['WAITING','STARTING','CONVERTING','TRANSFERRING','VERIFYING'].includes(item.state)?`<button class="button ghost ps5-queue-action" data-action="cancel" data-id="${attr(item.id)}">Cancel</button>`:''}${['FAILED','CANCELLED'].includes(item.state)?`<button class="button ghost ps5-queue-action" data-action="retry" data-id="${attr(item.id)}">Retry</button>`:''}</div></article>`).join(''):'The PS5 queue is empty.';document.querySelectorAll('.ps5-queue-action').forEach(b=>b.onclick=async()=>{try{await api(`/api/ps5/queue/${encodeURIComponent(b.dataset.id)}/${b.dataset.action}`,{method:'POST'});await loadPS5Queue()}catch(error){toast(error.message,'error')}})}
$('pausePS5Queue').onclick=()=>api('/api/ps5/queue/pause',{method:'POST'}).then(()=>toast('PS5 queue paused after the active game')).catch(e=>toast(e.message,'error'));$('resumePS5Queue').onclick=()=>api('/api/ps5/queue/resume',{method:'POST'}).then(()=>toast('PS5 queue resumed','success')).catch(e=>toast(e.message,'error'));$('clearPS5Queue').onclick=()=>api('/api/ps5/queue/completed',{method:'DELETE'}).then(loadPS5Queue).catch(e=>toast(e.message,'error'));
function connectEvents(){const source=new EventSource('/api/events');source.onopen=()=>{$('eventStatus').textContent='Live updates connected';loadPS5Queue()};source.onerror=()=>{$('eventStatus').textContent='Reconnecting live updates…'};['queue.progress','queue.item_started','queue.item_completed','queue.item_failed','queue.item_cancelled','queue.completed'].forEach(type=>source.addEventListener(type,event=>{const envelope=JSON.parse(event.data),item=envelope.payload;if(type==='queue.item_completed')toast(`✓ ${item.game.title} installed`,'success');if(type==='queue.item_failed')toast(`${item.game.title} failed: ${item.error}`,'error');if(type==='queue.completed'){toast('Installation queue completed','success');notify('PS3 installation queue completed')}loadQueue()}));['scan.host_found','console.connected','games.updated'].forEach(type=>source.addEventListener(type,()=>loadConsoles()));
['ps2.job.started','ps2.conversion.progress','ps2.write.progress','ps2.job.completed','ps2.job.failed','ps2.job.paused','ps2.job.cancelled','ps2.queue.completed'].forEach(type=>source.addEventListener(type,event=>{const envelope=JSON.parse(event.data),item=envelope.payload;if(type==='ps2.job.completed')toast(`✓ ${item.game.title} installed to ${item.usb_id}`,'success');if(type==='ps2.job.failed')toast(`${item.game.title} failed: ${item.error}`,'error');if(type==='ps2.job.paused')toast(`USB disconnected. PS2 queue paused for ${item.usb_id}`,'error');if(type==='ps2.queue.completed'){const message=`PS2 queue completed: ${item.completed} installed, ${item.failed} failed`;toast(message,item.failed?'error':'success');notify(message)}loadPS2Queue()}));['ps2.usb.connected','ps2.usb.disconnected','ps2.usb.prepared'].forEach(type=>source.addEventListener(type,()=>loadUSB()));['ps2.covers.cached','ps2.covers.failed'].forEach(type=>source.addEventListener(type,()=>loadPS2CoverStatus()));['ps4.covers.cached','ps4.covers.failed'].forEach(type=>source.addEventListener(type,()=>loadPS4CoverStatus()));['ps4.job.started','ps4.pkg.serving','ps4.install.requested','ps4.install.reattached','ps4.download.progress','ps4.job.paused','ps4.job.resumed','ps4.job.completed','ps4.job.failed','ps4.job.cancelled','ps4.queue.completed'].forEach(type=>source.addEventListener(type,event=>{const envelope=JSON.parse(event.data),item=envelope.payload;if(type==='ps4.job.completed')toast(`✓ ${item.package.title} installed on PS4`,'success');if(type==='ps4.job.failed')toast(`${item.package.title} failed: ${item.error}`,'error');if(type==='ps4.install.reattached')toast(`Resumed an install already running on the PS4: ${item.package.title}`,'success');if(type==='ps4.queue.completed'){const message=`PS4 queue completed: ${item.completed} installed, ${item.failed} failed`;toast(message,item.failed?'error':'success');notify(message)}loadPS4Queue()}));['ps4.scan.host_found','ps4.console.connected'].forEach(type=>source.addEventListener(type,()=>loadPS4Consoles()));['ps5.queue.progress','ps5.queue.item_started','ps5.queue.item_completed','ps5.queue.item_failed','ps5.queue.item_cancelled','ps5.queue.completed'].forEach(type=>source.addEventListener(type,event=>{const envelope=JSON.parse(event.data),item=envelope.payload;if(type==='ps5.queue.item_completed')toast(item.game.format==='pkg'?`PS5 installation started for ${item.game.title}`:`✓ ${item.game.title} copied to ShadowMountPlus`,'success');if(type==='ps5.queue.item_failed')toast(`${item.game.title} failed: ${item.error}`,'error');if(type==='ps5.queue.completed'){toast('PS5 queue completed','success');notify('PS5 queue completed')}loadPS5Queue()}));['ps5.scan.host_found','ps5.console.connected'].forEach(type=>source.addEventListener(type,()=>loadPS5Consoles()));const pullLoaders={ps3:loadQueue,ps4:loadPS4Queue,ps5:loadPS5Queue};Object.entries(pullLoaders).forEach(([platform,loader])=>['queue.progress','queue.item_started','queue.item_completed','queue.item_failed','queue.item_cancelled','queue.completed'].forEach(suffix=>source.addEventListener(`${platform}.pull.${suffix}`,event=>{const item=JSON.parse(event.data).payload;if(suffix==='queue.item_completed'){toast(`✓ ${item.game.title} pulled from ${platform.toUpperCase()}`,'success');if(platform==='ps3')loadGames();if(platform==='ps4')loadPS4Games();if(platform==='ps5')loadPS5Games()}if(suffix==='queue.item_failed')toast(`${item.game.title} pull failed: ${item.error}`,'error');loader()})));connectFPKGEvents(source);connectPS5ConversionEvents(source)}
function connectPS5ConversionEvents(source){
  for(const event of ['created','item_started','progress','item_completed','item_failed','item_cancelled','item_retried','completed','store_failed']){
    source.addEventListener(`ps5.conversion.queue.${event}`,message=>{
      const item=JSON.parse(message.data).payload;
      if(event==='item_completed'){
        toast(`Created ${item.filename}`,'success');
        loadPS5Games();
      }
      if(event==='item_failed')toast(`${item.game.title} conversion failed: ${item.error}`,'error');
      if(event==='store_failed')toast(item.error,'error');
      loadPS5Queue();
    });
  }
}
function connectFPKGEvents(source){['ps2.fpkg.job.started','ps2.fpkg.job.progress','ps2.fpkg.job.completed','ps2.fpkg.job.failed','ps2.fpkg.job.cancelled'].forEach(type=>source.addEventListener(type,event=>{const item=JSON.parse(event.data).payload;if(type==='ps2.fpkg.job.completed'){toast(`✓ ${item.game.title} PS4 FPKG created`,'success');loadPS4Games()}if(type==='ps2.fpkg.job.failed')toast(`${item.game.title} FPKG failed: ${item.error}`,'error');loadPS2FPKGQueue()}))}
$('notifyBtn').onclick=async()=>{if(!('Notification'in window))return toast('Browser notifications are unavailable','error');const permission=await Notification.requestPermission();toast(permission==='granted'?'Notifications enabled':'Notifications were not enabled',permission==='granted'?'success':'')};
function notify(body){if('Notification'in window&&Notification.permission==='granted')new Notification('PlayStation Manager',{body})}
function escapeHTML(value){return String(value).replace(/[&<>'"]/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;',"'":'&#39;','"':'&quot;'}[c]))}function attr(value){return escapeHTML(value)}
Promise.all([loadPS2Games(),loadPS2CoverStatus(),loadPS2FPKGStatus(),loadUSB(),loadPS2Queue(),loadPS2FPKGQueue(),loadGames(),loadConsoles(),loadQueue(),loadPS4Games(),loadFPKGiStatus(),loadPS4CoverStatus(),loadPS4Consoles(),loadPS4Queue(),loadPS5Games(),loadPS5Consoles(),loadPS5Queue()]).catch(()=>{});connectEvents();

function bindPruneConsoles(platform){const cfg={ps3:{btn:'pruneConsoles',api:'/api/consoles/prune',key:'consoles',sel:'console',load:()=>loadConsoles()},ps4:{btn:'ps4PruneConsoles',api:'/api/ps4/consoles/prune',key:'ps4Consoles',sel:'ps4Console',load:()=>loadPS4Consoles()},ps5:{btn:'ps5PruneConsoles',api:'/api/ps5/consoles/prune',key:'ps5Consoles',sel:'ps5Console',load:()=>loadPS5Consoles()}}[platform],button=$(cfg.btn);if(!button)return;button.onclick=async()=>{const label=button.textContent;button.disabled=true;button.textContent='Checking…';try{const result=await api(cfg.api,{method:'POST'}),removed=result.removed||[];if(removed.includes(state[cfg.sel]))state[cfg.sel]=null;await cfg.load();toast(removed.length?`Removed ${removed.length} offline console${removed.length===1?'':'s'}`:'All listed consoles are online')}catch(error){toast(error.message,'error')}finally{button.disabled=false;button.textContent=label}}}
['ps3','ps4','ps5'].forEach(bindPruneConsoles);
