import React, { useState, useRef, useEffect } from 'react';
import './App.css';

const API_BASE = import.meta.env.VITE_API_BASE_URL || 'http://localhost:8081';

type View = 'login' | 'register' | 'upload';
type Tab = 'documents' | 'videos';

interface AIResult {
  category: string;
  ai_summary: string;
  security_risk: string;
  compliance_status: string;
  extracted_fields: string;
}

interface FileUpload {
  id: string;
  progress: number;
  status: string;
  error?: string;
  result?: AIResult;
  isPolling?: boolean;
  type?: 'document' | 'video';
  source_url?: string;
  download_url?: string;
}

const App: React.FC = () => {
  const [view, setView] = useState<View>(localStorage.getItem('token') ? 'upload' : 'login');
  const [activeTab, setActiveTab] = useState<Tab>('documents');
  const [files, setFiles] = useState<File[]>([]);
  const [videoUrl, setVideoUrl] = useState('');
  const [startTime, setStartTime] = useState('');
  const [endTime, setEndTime] = useState('');
  const [videoQuality, setVideoQuality] = useState('best');
  const [includeSubtitles, setIncludeSubtitles] = useState(false);
  const [downloadFormat, setDownloadFormat] = useState<'mp4' | 'mp3' | 'm4a'>('mp4');
  const [uploads, setUploads] = useState<Record<string, FileUpload>>({});
  const [isUploading, setIsUploading] = useState(false);
  const [authData, setAuthData] = useState({ username: '', password: '', email: '' });
  const [authError, setAuthError] = useState('');
  const fileInputRef = useRef<HTMLInputElement>(null);

  // SSE for AI results or Video completion
  useEffect(() => {
    const activePolling = Object.values(uploads).filter(u => u.isPolling);
    if (activePolling.length === 0) return;

    activePolling.forEach(upload => {
      // Use a unique ID for the stream instance
      const streamId = `sse_${upload.id}`;
      // Check if already streaming
      if ((window as any)[streamId]) return;

      const token = localStorage.getItem('token');
      const eventSource = new EventSource(`${API_BASE}/api/status-stream/${upload.id}?token=${token}`);
      (window as any)[streamId] = eventSource;

      eventSource.onmessage = (event) => {
        try {
          const data = JSON.parse(event.data);
          if (data.is_completed || data.ai_summary || data.download_url) {
            setUploads(prev => ({
              ...prev,
              [upload.id]: { 
                ...prev[upload.id], 
                status: data.download_url ? 'Video Ready' : 'AI Analysis Ready', 
                progress: 100,
                isPolling: false,
                download_url: data.download_url,
                result: data.ai_summary ? {
                  category: data.category,
                  ai_summary: data.ai_summary,
                  security_risk: data.security_risk,
                  compliance_status: data.compliance_status,
                  extracted_fields: data.extracted_fields
                } : undefined
              }
            }));
            eventSource.close();
            delete (window as any)[streamId];
          } else {
            // Granular status updates
            setUploads(prev => {
              const current = prev[upload.id];
              if (!current) return prev;
              
              const progressMatch = data.status.match(/(\d+\.?\d*)%/);
              const newProgress = progressMatch ? parseFloat(progressMatch[1]) : current.progress;

              return {
                ...prev,
                [upload.id]: { 
                  ...current, 
                  status: data.status,
                  progress: newProgress
                }
              };
            });
          }
        } catch (e) {
          console.error("SSE parse error", e);
        }
      };

      eventSource.onerror = (e) => {
        console.error("SSE error", e);
        eventSource.close();
        delete (window as any)[streamId];
        // Optional: retry after a delay if not completed
      };
    });

    return () => {
        // We don't necessarily want to close active streams on every uploads change
        // because that defeats the purpose of SSE. 
        // But we should clean up finished ones.
    };
  }, [uploads]);

  const authorizedFetch = async (url: string, options: RequestInit = {}): Promise<Response> => {
    let token = localStorage.getItem('token');
    const headers = {
      ...(options.headers || {}),
      'Authorization': `Bearer ${token}`
    };

    let res = await fetch(url, { ...options, headers });

    if (res.status === 401) {
      const refreshToken = localStorage.getItem('refreshToken');
      if (!refreshToken) {
        logout();
        throw new Error('Unauthorized');
      }

      // Try to refresh
      const refreshRes = await fetch(`${API_BASE}/api/refresh`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ refreshToken })
      });

      if (refreshRes.ok) {
        const data = await refreshRes.json();
        localStorage.setItem('token', data.token);
        localStorage.setItem('refreshToken', data.refreshToken);
        
        // Retry original request with new token
        return fetch(url, {
          ...options,
          headers: {
            ...(options.headers || {}),
            'Authorization': `Bearer ${data.token}`
          }
        });
      } else {
        logout();
        throw new Error('Session expired');
      }
    }

    return res;
  };

  const handleAuth = async (e: React.FormEvent) => {
    e.preventDefault();
    setAuthError('');
    const endpoint = view === 'login' ? '/api/login' : '/api/register';
    try {
      const res = await fetch(`${API_BASE}${endpoint}`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(authData)
      });
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || 'Auth failed');
      
      if (view === 'login') {
        localStorage.setItem('token', data.token);
        localStorage.setItem('refreshToken', data.refreshToken);
        setView('upload');
      } else {
        setView('login');
        alert('Registered successfully! Please login.');
      }
    } catch (err: any) {
      setAuthError(err.message);
    }
  };

  const uploadSingleFile = async (file: File) => {
    const sessionID = "up_" + Math.random().toString(36).substring(7);
    const chunkSize = 5 * 1024 * 1024;

    const update = (patch: Partial<FileUpload>) => {
      setUploads(prev => ({
        ...prev,
        [sessionID]: { ...(prev[sessionID] || { id: sessionID, progress: 0, status: 'Starting...', type: 'document' }), ...patch }
      }));
    };

    try {
      update({ status: 'Hashing...' });
      const hash = `hash-${file.name}-${file.size}`;
      
      update({ progress: 5, status: 'Preparing...' });
      const handshakeResp = await authorizedFetch(`${API_BASE}/api/handshake`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ fileName: file.name, fileSize: file.size, fileHash: hash, chunkSize })
      });

      if (!handshakeResp.ok) throw new Error('Handshake failed');
      const { uploadId } = await handshakeResp.json();
      
      setUploads(prev => {
        const entry = prev[sessionID];
        delete prev[sessionID];
        return { ...prev, [uploadId]: { ...entry, id: uploadId } };
      });

      const totalChunks = Math.ceil(file.size / chunkSize);
      for (let i = 0; i < totalChunks; i++) {
        const start = i * chunkSize;
        const end = Math.min(file.size, start + chunkSize);
        const chunk = file.slice(start, end);

        const progress = Math.round(((i + 1) / totalChunks) * 85);
        setUploads(prev => ({
          ...prev,
          [uploadId]: { ...prev[uploadId], progress, status: `Uploading ${i+1}/${totalChunks}` }
        }));
        
        await authorizedFetch(`${API_BASE}/api/upload/${uploadId}`, {
          method: 'PUT',
          headers: {
            'Content-Range': `bytes ${start}-${end}/${file.size}`
          },
          body: chunk
        });
      }

      update({ progress: 95, status: 'Finalizing...' });
      await authorizedFetch(`${API_BASE}/api/finalize/${uploadId}`, {
        method: 'POST'
      });

      setUploads(prev => ({ 
        ...prev, 
        [uploadId]: { ...prev[uploadId], progress: 100, status: 'Processing AI Analysis...', isPolling: true } 
      }));
    } catch (err: any) {
      setUploads(prev => ({ ...prev, [sessionID]: { ...prev[sessionID], status: 'Error', error: err.message } }));
    }
  };

  const handleVideoDownload = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!videoUrl) return;
    
    try {
      const res = await authorizedFetch(`${API_BASE}/api/video-download`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ 
          url: videoUrl, 
          format: downloadFormat,
          quality: videoQuality,
          startTime: startTime,
          endTime: endTime,
          subtitles: includeSubtitles
        })
      });
      const data = await res.json();
      if (!res.ok) throw new Error(data.error);

      setUploads(prev => ({
        ...prev,
        [data.uploadId]: { 
            id: data.uploadId, 
            progress: 50, 
            status: 'Task Queued...', 
            type: 'video', 
            source_url: videoUrl,
            isPolling: true 
        }
      }));
      setVideoUrl('');
    } catch (err: any) {
      alert("Error queueing video: " + err.message);
    }
  };

  const startUploadAll = async () => {
    setIsUploading(true);
    await Promise.all(files.map(file => uploadSingleFile(file)));
    setIsUploading(false);
    setFiles([]);
  };

  const logout = () => {
    localStorage.removeItem('token');
    localStorage.removeItem('refreshToken');
    setView('login');
  };

  if (view === 'login' || view === 'register') {
    return (
      <div className="container auth-wrapper">
        <div className="auth-card">
          <h1 style={{ textAlign: 'center', marginBottom: '24px', fontSize: '28px' }}>🚀 Floci Hub</h1>
          <div className="auth-tabs">
            <div className={`auth-tab ${view === 'login' ? 'active' : ''}`} onClick={() => setView('login')}>Sign In</div>
            <div className={`auth-tab ${view === 'register' ? 'active' : ''}`} onClick={() => setView('register')}>Sign Up</div>
          </div>
          <form onSubmit={handleAuth}>
            <div className="form-group">
              <label className="label">Username</label>
              <input className="input" placeholder="Enter username" value={authData.username} onChange={e => setAuthData({...authData, username: e.target.value})} required />
            </div>
            {view === 'register' && (
              <div className="form-group">
                <label className="label">Email Address</label>
                <input className="input" type="email" placeholder="name@company.com" value={authData.email} onChange={e => setAuthData({...authData, email: e.target.value})} required />
              </div>
            )}
            <div className="form-group">
              <label className="label">Password</label>
              <input className="input" type="password" placeholder="••••••••" value={authData.password} onChange={e => setAuthData({...authData, password: e.target.value})} required />
            </div>
            <button className="btn-primary" type="submit">{view === 'login' ? 'Continue' : 'Create Account'}</button>
            {authError && <p style={{ color: 'var(--error)', marginTop: '16px', textAlign: 'center', fontSize: '14px' }}>{authError}</p>}
          </form>
        </div>
      </div>
    );
  }

  return (
    <div className="container">
      <header style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '40px' }}>
        <div>
          <h1 style={{ fontSize: '32px', fontWeight: 800 }}>Media Intelligence</h1>
          <div style={{ display: 'flex', gap: '20px', marginTop: '12px' }}>
            <span className={`page-tab ${activeTab === 'documents' ? 'active' : ''}`} onClick={() => setActiveTab('documents')}>Documents</span>
            <span className={`page-tab ${activeTab === 'videos' ? 'active' : ''}`} onClick={() => setActiveTab('videos')}>Video Slinger</span>
          </div>
        </div>
        <button onClick={logout} className="btn-secondary">Sign Out</button>
      </header>

      <div className="upload-card">
        {activeTab === 'documents' ? (
          <div>
            <div className="dropzone" onClick={() => !isUploading && fileInputRef.current?.click()}>
              <svg className="upload-icon" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path strokeLinecap="round" strokeLinejoin="round" strokeWidth={1.5} d="M7 16a4 4 0 01-.88-7.903A5 5 0 1115.9 6L16 6a5 5 0 011 9.9M15 13l-3-3m0 0l-3 3m3-3v12" /></svg>
              <h2 style={{ marginBottom: '8px' }}>{files.length > 0 ? `${files.length} Files Ready` : "Upload Documents"}</h2>
              <p style={{ color: 'var(--text-muted)', marginBottom: '24px' }}>Analyze contracts, reports, and code instantly</p>
              <input type="file" ref={fileInputRef} multiple onChange={e => setFiles(Array.from(e.target.files || []))} style={{ display: 'none' }} />
              {!isUploading && !files.length && <button className="btn-secondary">Browse Files</button>}
            </div>
            {files.length > 0 && !isUploading && (
              <div style={{ marginTop: '32px', display: 'flex', gap: '16px' }}>
                <button className="btn-primary" onClick={startUploadAll}>Start Distributed Analysis</button>
                <button className="btn-secondary" onClick={() => setFiles([])}>Clear</button>
              </div>
            )}
          </div>
        ) : (
          <div style={{ textAlign: 'center', padding: '20px' }}>
            <h2>Fast Video Downloader</h2>
            <p style={{ color: 'var(--text-muted)', marginBottom: '32px' }}>Enter a YouTube or Social Media URL below</p>
            <form onSubmit={handleVideoDownload} style={{ maxWidth: '600px', margin: '0 auto' }}>
              <div style={{ display: 'flex', gap: '12px', marginBottom: '16px' }}>
                <input 
                  type="text" 
                  placeholder="Paste video URL (YouTube, TikTok, Twitter...)" 
                  className="glass-input"
                  value={videoUrl}
                  onChange={(e) => setVideoUrl(e.target.value)}
                  style={{ flex: 1, height: '48px', textAlign: 'left', padding: '0 20px' }}
                />
              </div>

              <div style={{ display: 'flex', justifyContent: 'center', gap: '12px', marginBottom: '20px' }}>
                <div 
                  className={`ai-tag ${downloadFormat === 'mp4' ? 'tag-safe' : 'tag-info'}`} 
                  style={{ cursor: 'pointer', opacity: downloadFormat === 'mp4' ? 1 : 0.5, flex: 1, height: '40px', display: 'flex', alignItems: 'center', justifyContent: 'center' }}
                  onClick={() => setDownloadFormat('mp4')}
                >
                  📺 MP4 Video
                </div>
                <div 
                  className={`ai-tag ${downloadFormat === 'm4a' ? 'tag-safe' : 'tag-info'}`} 
                  style={{ cursor: 'pointer', opacity: downloadFormat === 'm4a' ? 1 : 0.5, flex: 1, height: '40px', display: 'flex', alignItems: 'center', justifyContent: 'center' }}
                  onClick={() => setDownloadFormat('m4a')}
                >
                  ⚡ M4A (Fast)
                </div>
                <div 
                  className={`ai-tag ${downloadFormat === 'mp3' ? 'tag-safe' : 'tag-info'}`} 
                  style={{ cursor: 'pointer', opacity: downloadFormat === 'mp3' ? 1 : 0.5, flex: 1, height: '40px', display: 'flex', alignItems: 'center', justifyContent: 'center' }}
                  onClick={() => setDownloadFormat('mp3')}
                >
                  🎵 MP3 Audio
                </div>
              </div>

              <div style={{ display: 'flex', gap: '12px', marginBottom: '20px', flexWrap: 'wrap' }}>
                {downloadFormat === 'mp4' && (
                  <div style={{ flex: '1 1 100%', display: 'flex', gap: '12px' }}>
                    <select 
                      className="glass-input" 
                      value={videoQuality}
                      onChange={(e) => setVideoQuality(e.target.value)}
                      style={{ flex: 1, height: '42px', fontSize: '13px' }}
                    >
                      <option value="best">📺 Chất lượng: Tốt nhất</option>
                      <option value="1080">📺 Full HD 1080p</option>
                      <option value="720">📺 HD 720p</option>
                      <option value="360">📺 SD 360p</option>
                    </select>
                  </div>
                )}
                
                <div style={{ flex: 1, display: 'flex', gap: '12px' }}>
                  <div style={{ flex: 1, display: 'flex', flexDirection: 'column', gap: '4px' }}>
                    <label style={{ fontSize: '11px', color: 'var(--text-muted)' }}>⏱️ Bắt đầu (Trống = Full)</label>
                    <input 
                      type="time" 
                      step="1"
                      className="glass-input"
                      value={startTime}
                      onChange={(e) => setStartTime(e.target.value)}
                      style={{ width: '100%', height: '42px', fontSize: '13px', textAlign: 'center' }}
                    />
                  </div>
                  <div style={{ flex: 1, display: 'flex', flexDirection: 'column', gap: '4px' }}>
                    <label style={{ fontSize: '11px', color: 'var(--text-muted)' }}>⏱️ Kết thúc (Trống = Full)</label>
                    <input 
                      type="time" 
                      step="1"
                      className="glass-input"
                      value={endTime}
                      onChange={(e) => setEndTime(e.target.value)}
                      style={{ width: '100%', height: '42px', fontSize: '13px', textAlign: 'center' }}
                    />
                  </div>
                </div>
              </div>

              {downloadFormat === 'mp4' && (
                <div style={{ display: 'flex', alignItems: 'center', gap: '8px', marginBottom: '20px', justifyContent: 'center' }}>
                  <input 
                    type="checkbox" 
                    id="subtitles" 
                    checked={includeSubtitles} 
                    onChange={(e) => setIncludeSubtitles(e.target.checked)} 
                  />
                  <label htmlFor="subtitles" style={{ fontSize: '14px', cursor: 'pointer' }}>📝 Trích xuất phụ đề (nếu có)</label>
                </div>
              )}
              <button 
                className="btn-primary" 
                type="submit"
                disabled={!videoUrl}
              >
                🚀 Tải {downloadFormat.toUpperCase()} (Chạy Ngầm)
              </button>
            </form>
          </div>
        )}

        <div style={{ marginTop: '40px' }}>
          {Object.values(uploads).reverse().filter(u => activeTab === 'documents' ? u.type !== 'video' : u.type === 'video').map((upload) => (
            <div key={upload.id} className="file-item">
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start' }}>
                <div>
                  <h3 style={{ fontSize: '16px', fontWeight: 600, maxWidth: '200px', overflow: 'hidden', textOverflow: 'ellipsis' }}>
                    {upload.type === 'video' ? (upload.source_url || upload.id) : (upload.id.startsWith('up_') ? 'Pending...' : upload.id)}
                  </h3>
                  <p style={{ fontSize: '13px', color: 'var(--text-muted)' }}>{upload.status}</p>
                </div>
                {upload.download_url && (
                  <div style={{ display: 'flex', gap: '8px', alignItems: 'center' }}>
                    <div style={{ position: 'relative', group: 'true' }} className="qr-container">
                      <img 
                        src={`https://api.qrserver.com/v1/create-qr-code/?size=100x100&data=${encodeURIComponent(upload.download_url)}`} 
                        alt="QR Code"
                        style={{ width: '32px', height: '32px', borderRadius: '4px', cursor: 'pointer', border: '1px solid var(--border)' }}
                      />
                      <div className="qr-tooltip">
                        <img 
                          src={`https://api.qrserver.com/v1/create-qr-code/?size=200x200&data=${encodeURIComponent(upload.download_url)}`} 
                          alt="QR Large"
                          style={{ width: '150px', height: '150px' }}
                        />
                        <p style={{ margin: '8px 0 0', fontSize: '12px', textAlign: 'center' }}>Scan to Mobile</p>
                      </div>
                    </div>
                    <a href={upload.download_url} target="_blank" rel="noreferrer" className="ai-tag tag-safe" style={{ textDecoration: 'none' }}>⬇️ Download Ready</a>
                  </div>
                )}
              </div>
              
              <div className="progress-bar">
                <div className="progress-fill" style={{ width: `${upload.progress}%`, background: upload.error ? 'var(--error)' : (upload.type === 'video' ? 'var(--info)' : undefined) }}></div>
              </div>

              {upload.result && (
                <div className="ai-grid">
                  <div className="ai-tag tag-info">📂 {upload.result.category}</div>
                  <div className={`ai-tag ${upload.result.security_risk?.includes('Low') ? 'tag-safe' : 'tag-risk'}`}>🛡️ {upload.result.security_risk}</div>
                  <div className="ai-tag tag-info">⚖️ {upload.result.compliance_status}</div>
                  <div style={{ gridColumn: '1 / -1' }} className="summary-text"><strong>Analysis:</strong> {upload.result.ai_summary}</div>
                </div>
              )}
            </div>
          ))}
        </div>
      </div>
    </div>
  );
};

export default App;
