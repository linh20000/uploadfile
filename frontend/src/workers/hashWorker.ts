// hashWorker.js
self.onmessage = async (e) => {
  const { file } = e.data;
  
  const hashBuffer = await crypto.subtle.digest('SHA-256', await file.arrayBuffer());
  const hashArray = Array.from(new Uint8Array(hashBuffer));
  const hashHex = hashArray.map(b => b.toString(16).padStart(2, '0')).join('');
  
  self.postMessage({ hash: hashHex });
};
