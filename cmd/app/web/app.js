const form = document.getElementById('uploadForm');
const fileInput = document.getElementById('fileInput');
const submitBtn = document.getElementById('submitBtn');
const statusEl = document.getElementById('status');
const phaseEl = document.getElementById('phase');
const progressText = document.getElementById('progressText');
const errorEl = document.getElementById('error');
const downloadLink = document.getElementById('downloadLink');
const spinner = document.getElementById('spinner');
const uploadWrap = document.getElementById('uploadProgressWrap');
const uploadBar = document.getElementById('uploadBar');
const uploadPct = document.getElementById('uploadPct');

let pollTimer = null;

function setUploadProgress(pct){
  uploadWrap.classList.remove('hidden');
  uploadBar.style.width = pct + '%';
  uploadPct.textContent = pct + '%';
}

form.addEventListener('submit', function(e){
  e.preventDefault();
  const file = fileInput.files[0];
  if(!file){ errorEl.textContent = 'Pilih file .xlsx terlebih dahulu.'; return; }
  errorEl.textContent = '';
  phaseEl.textContent = 'Mengunggah...';
  progressText.textContent = '';
  statusEl.classList.remove('hidden');
  spinner.classList.remove('hidden');
  downloadLink.classList.add('hidden');
  submitBtn.disabled = true;
  uploadBar.style.width = '0%';
  uploadPct.textContent = '0%';
  uploadWrap.classList.remove('hidden');

  const xhr = new XMLHttpRequest();
  xhr.open('POST', '/api/jobs');
  xhr.upload.onprogress = function(ev){
    if(ev.lengthComputable){
      const pct = Math.round(ev.loaded/ev.total*100);
      setUploadProgress(pct);
    }
  };
  xhr.onload = function(){
    if(xhr.status !== 201){
      let msg = 'Gagal mengunggah.';
      try{ const j=JSON.parse(xhr.responseText); if(j.error) msg=j.error; }catch(_){}
      spinner.classList.add('hidden');
      uploadWrap.classList.add('hidden');
      errorEl.textContent = msg;
      submitBtn.disabled = false;
      return;
    }
    let data;
    try{ data = JSON.parse(xhr.responseText); }catch(_){ data={}; }
    const id = data.id;
    uploadWrap.classList.add('hidden');
    phaseEl.textContent = 'Memproses...';
    pollStatus(id);
  };
  xhr.onerror = function(){
    spinner.classList.add('hidden');
    errorEl.textContent = 'Gagal terhubung ke server.';
    submitBtn.disabled = false;
  };
  const fd = new FormData();
  fd.append('file', file, file.name);
  xhr.send(fd);
});

function pollStatus(id){
  if(pollTimer) clearInterval(pollTimer);
  pollTimer = setInterval(function(){
    fetch('/api/jobs/'+encodeURIComponent(id))
      .then(function(r){ return r.json().then(function(j){ return {ok:r.ok,status:r.status,body:j}; }); })
      .then(function(res){
        if(!res.ok){
          clearInterval(pollTimer);
          spinner.classList.add('hidden');
          errorEl.textContent = res.body.error || 'Job tidak ditemukan.';
          submitBtn.disabled = false;
          return;
        }
        const s = res.body;
        phaseEl.textContent = s.message || s.phase;
        let t = '';
        if(s.batchesCompleted||s.ordersProcessed) t += 'Batch: '+s.batchesCompleted+' • Order: '+s.ordersProcessed;
        if(s.chunksCompleted) t += (t?' • ':'')+'Chunk PDF: '+s.chunksCompleted + (s.lastChunkPages?' ('+s.lastChunkPages+' hal.)':'');
        progressText.textContent = t;
        if(s.phase==='complete'){
          clearInterval(pollTimer);
          spinner.classList.add('hidden');
          downloadLink.href = '/api/jobs/'+encodeURIComponent(id)+'/download';
          downloadLink.classList.remove('hidden');
          downloadLink.textContent = 'Unduh ZIP';
          submitBtn.disabled = false;
          // auto download
          window.location.href = downloadLink.href;
        } else if(s.phase==='failed'){
          clearInterval(pollTimer);
          spinner.classList.add('hidden');
          errorEl.textContent = s.error || s.message || 'Gagal memproses workbook.';
          submitBtn.disabled = false;
        }
      })
      .catch(function(){
        clearInterval(pollTimer);
        spinner.classList.add('hidden');
        errorEl.textContent = 'Gagal memuat status.';
        submitBtn.disabled = false;
      });
  }, 1000);
}
