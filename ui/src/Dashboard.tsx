import { useEffect, useState, useMemo, useCallback, useRef } from 'react';
import { 
  GitBranch, LayoutDashboard, Share2, 
  Clock, Search, List, Map, Info, ChevronRight, X, Radio,
  Tag, Shield, Wrench, Settings, AlertTriangle, User, Globe
} from 'lucide-react';
import ForceGraph2D from 'react-force-graph-2d';
import { useSynapseStream } from './hooks/useSynapseStream';

const TypeBadge = ({ type }: { type: string }) => {
  const styles: Record<string, string> = {
    fact: 'bg-blue-950 text-blue-400 border-blue-900',
    decision: 'bg-purple-950 text-purple-400 border-purple-900',
    task: 'bg-orange-950 text-orange-400 border-orange-900',
    config: 'bg-slate-800 text-slate-400 border-slate-700',
    incident: 'bg-red-950 text-red-400 border-red-900',
  };
  
  const icons: Record<string, any> = {
    fact: Shield,
    decision: Tag,
    task: Clock,
    config: Settings,
    incident: AlertTriangle,
    tool: Wrench,
  };

  const Icon = icons[type] || Info;

  return (
    <span className={`flex items-center gap-1.5 px-2 py-0.5 rounded text-[10px] font-bold uppercase tracking-tighter border ${styles[type] || styles.fact}`}>
      <Icon size={10} />
      {type}
    </span>
  );
};

const Dashboard = () => {
  const [view, setView] = useState<'log' | 'map'>('log');
  const [search, setSearch] = useState('');
  const [status, setStatus] = useState<any>(null);
  const [entities, setEntities] = useState<any[]>([]);
  const [projects, setProjects] = useState<any[]>([]);
  const [graphData, setGraphData] = useState<any>({ nodes: [], links: [] });
  const [inspectorNode, setInspectorNode] = useState<any>(null);
  const [lastUpdate, setLastUpdate] = useState<string | null>(null);
  const containerRef = useRef<HTMLDivElement>(null);
  const fgRef = useRef<any>(null);
  const [dimensions, setDimensions] = useState({ width: 800, height: 600 });

  const fetchData = useCallback(() => {
    fetch('/api/status').then(res => res.json()).then(setStatus);
    fetch('/api/entities').then(res => res.json()).then(setEntities);
    fetch('/api/projects').then(res => res.json()).then(setProjects);
    fetch('/api/graph').then(res => res.json()).then(setGraphData);
  }, []);

  useEffect(() => {
    fetchData();
  }, [fetchData]);

  useEffect(() => {
    const handleResize = () => {
      if (containerRef.current) {
        setDimensions({
          width: containerRef.current.offsetWidth,
          height: containerRef.current.offsetHeight
        });
      }
    };
    window.addEventListener('resize', handleResize);
    handleResize();
    return () => window.removeEventListener('resize', handleResize);
  }, [view]);

  const handleStreamEvent = useCallback((event: any) => {
    setLastUpdate(event?.payload?.name || event?.type || 'update');
    fetchData();
    setTimeout(() => setLastUpdate(null), 3000);
  }, [fetchData]);

  const { isLive } = useSynapseStream(handleStreamEvent);

  const filteredEntities = useMemo(() => {
    if (!search) return entities;
    const q = search.toLowerCase();
    return entities.filter(e => 
      e.name.toLowerCase().includes(q) || 
      e.metadata.entity_type.toLowerCase().includes(q) ||
      e.metadata.keywords?.some((k: string) => k.toLowerCase().includes(q))
    );
  }, [entities, search]);

  const filteredProjects = useMemo(() => {
    if (!search) return projects;
    const q = search.toLowerCase();
    return projects.filter(p => 
      p.project_id.toLowerCase().includes(q) || 
      p.status.toLowerCase().includes(q)
    );
  }, [projects, search]);

  const filteredGraph = useMemo(() => {
    if (!search) return graphData;
    const q = search.toLowerCase();
    const nodes = graphData.nodes.filter((n: any) => n.id.toLowerCase().includes(q));
    const nodeIds = new Set(nodes.map((n: any) => n.id));
    const links = graphData.links.filter((l: any) => {
      const s = l.source.id || l.source;
      const t = l.target.id || l.target;
      return nodeIds.has(s) && nodeIds.has(t);
    });
    return { nodes, links };
  }, [graphData, search]);

  const handleNodeClick = (node: any) => {
    const fullData = entities.find(e => e.name === node.id) || projects.find(p => p.project_id === node.id);
    if (fullData) {
      setInspectorNode(fullData);
    }
  };

  const entityUpdatedAt = (entity: any) => {
    if (entity?.facts?.length) {
      return entity.facts[entity.facts.length - 1]?.date;
    }
    return entity?.metadata?.last_updated?.split('T')?.[0];
  };

  useEffect(() => {
    if (view === 'map' && fgRef.current) {
      fgRef.current.d3ReheatSimulation();
    }
  }, [graphData, view]);

  return (
    <div className="h-screen w-screen bg-slate-950 text-slate-50 font-mono flex flex-col overflow-hidden selection:bg-blue-500/30">
      {/* Navigation Header */}
      <header className="flex items-center justify-between p-4 border-b border-slate-800 bg-slate-950/80 backdrop-blur z-50 shrink-0">
        <div className="flex items-center gap-6">
          <div className="flex items-center gap-3">
            <div className="p-2 bg-blue-600 rounded-lg shadow-[0_0_15px_rgba(37,99,235,0.4)]">
              <LayoutDashboard size={18} />
            </div>
            <h1 className="text-lg font-bold tracking-tight hidden sm:block">Synapse Bridge</h1>
          </div>

          <div className="flex bg-slate-900 p-1 rounded-lg border border-slate-800">
            <button 
              onClick={() => setView('log')}
              className={`flex items-center gap-2 px-3 py-1 rounded-md text-xs font-bold transition-all ${view === 'log' ? 'bg-slate-800 text-blue-400 shadow-inner' : 'text-slate-500 hover:text-slate-300'}`}
            >
              <List size={14} /> Log View
            </button>
            <button 
              onClick={() => setView('map')}
              className={`flex items-center gap-2 px-3 py-1 rounded-md text-xs font-bold transition-all ${view === 'map' ? 'bg-slate-800 text-blue-400 shadow-inner' : 'text-slate-500 hover:text-slate-300'}`}
            >
              <Map size={14} /> Map View
            </button>
          </div>
        </div>

        <div className="flex items-center gap-4 flex-1 max-w-xl mx-8">
          <div className="relative w-full group">
            <Search className="absolute left-3 top-1/2 -translate-y-1/2 text-slate-500 group-focus-within:text-blue-400 transition-colors" size={16} />
            <input 
              type="text" 
              placeholder="Query Knowledge Graph..." 
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              className="w-full bg-slate-900 border border-slate-800 rounded-lg py-2 pl-10 pr-4 text-xs focus:outline-none focus:border-blue-500/50 focus:ring-1 focus:ring-blue-500/20 transition-all placeholder:text-slate-600"
            />
            {search && (
              <button onClick={() => setSearch('')} className="absolute right-3 top-1/2 -translate-y-1/2 text-slate-600 hover:text-slate-400">
                <X size={14} />
              </button>
            )}
          </div>
        </div>

        <div className="hidden lg:flex gap-4 items-center">
          <div className={`flex items-center gap-2 px-3 py-1.5 bg-slate-900 rounded-full border transition-all duration-500 ${isLive ? 'border-green-900/50 text-green-500 bg-green-950/10' : 'border-slate-800 text-slate-500'}`}>
            <Radio size={12} className={isLive ? 'animate-pulse' : ''} />
            <span className="text-[9px] font-black uppercase tracking-widest leading-none">{isLive ? 'Live' : 'Offline'}</span>
          </div>
          <div className="flex items-center gap-2 px-3 py-1.5 bg-slate-900 rounded-full border border-slate-800 text-[10px]">
            <GitBranch size={12} className="text-green-500" />
            <span className="text-slate-400 font-bold">{status?.head_hash?.substring(0, 7) || '...'}</span>
          </div>
        </div>
      </header>

      {/* Real-time Update Toast */}
      {lastUpdate && (
        <div className="fixed bottom-12 left-1/2 -translate-x-1/2 z-[100] animate-in fade-in slide-in-from-bottom-4 duration-300">
          <div className="bg-blue-600 text-white px-5 py-2.5 rounded-full shadow-[0_10px_40px_-10px_rgba(37,99,235,0.6)] flex items-center gap-3 border border-blue-400/50">
            <div className="p-1 bg-white/20 rounded-full">
              <Globe size={14} className="animate-spin" />
            </div>
            <span className="text-xs font-bold tracking-tight">Syncing Graph: {lastUpdate}</span>
          </div>
        </div>
      )}

      <main ref={containerRef} className="flex-1 relative overflow-hidden">
        {view === 'log' ? (
          <div className="p-8 max-w-7xl mx-auto grid grid-cols-1 lg:grid-cols-12 gap-10 h-full overflow-y-auto custom-scrollbar">
            {/* Left: Entities */}
            <div className="lg:col-span-8 space-y-10">
              <section>
                <div className="flex items-center justify-between mb-6">
                  <h2 className="flex items-center gap-2 text-xs font-black text-slate-500 uppercase tracking-[0.2em]">
                    <Share2 size={16} className="text-blue-500" /> Global Knowledge
                  </h2>
                  <span className="text-[10px] text-slate-600 font-bold">{filteredEntities.length} ENTITIES FOUND</span>
                </div>
                
                <div className="grid grid-cols-1 md:grid-cols-2 gap-5">
                  {filteredEntities.map((entity, i) => (
                    <div key={i} className={`group p-6 bg-slate-900/40 border rounded-2xl hover:border-blue-500/40 hover:bg-slate-900/60 transition-all duration-300 relative overflow-hidden ${lastUpdate === entity.name + '.jsonl' ? 'border-green-500 ring-4 ring-green-500/5 bg-green-950/5' : 'border-slate-800'}`}>
                      <div className="absolute top-0 right-0 p-3 flex gap-2">
                        <TypeBadge type={entity.facts?.[entity.facts.length - 1]?.type || 'fact'} />
                      </div>
                      
                      <div className="mb-4">
                          <h3 className="text-white font-black text-xl tracking-tight group-hover:text-blue-400 transition-colors">{entity.name}</h3>
                          <div className="text-[10px] text-slate-500 font-bold uppercase tracking-widest flex items-center gap-2">
                          {entity.metadata?.entity_type}
                          <span className="w-1 h-1 rounded-full bg-slate-700"></span>
                          {entityUpdatedAt(entity)}
                        </div>
                      </div>

                      <p className="text-sm text-slate-400 line-clamp-3 mb-6 leading-relaxed font-medium">
                        {entity.facts?.[entity.facts.length - 1]?.observation || 'Initial discovery recorded.'}
                      </p>

                      <div className="flex flex-wrap gap-2 pt-4 border-t border-slate-800/50">
                        {entity.metadata?.keywords?.map((k: string, j: number) => (
                          <button 
                            key={j} 
                            onClick={() => setSearch(k)}
                            className="text-[10px] px-2 py-0.5 bg-slate-950/50 border border-slate-800 rounded text-slate-500 hover:text-blue-400 hover:border-blue-500/50 transition-all"
                          >
                            #{k}
                          </button>
                        ))}
                      </div>

                      <div className="mt-4 flex items-center justify-between opacity-0 group-hover:opacity-100 transition-opacity">
                         <div className="flex -space-x-2">
                            <div className="w-6 h-6 rounded-full bg-blue-600 border-2 border-slate-900 flex items-center justify-center" title={entity.facts?.[0]?.author}>
                              <User size={10} className="text-white" />
                            </div>
                         </div>
                         <button onClick={() => setInspectorNode(entity)} className="text-[10px] font-bold text-blue-500 flex items-center gap-1 hover:underline">
                            View Line-Zero <ChevronRight size={12} />
                         </button>
                      </div>
                    </div>
                  ))}
                </div>
              </section>
            </div>

            {/* Right: Activity Log */}
            <div className="lg:col-span-4 border-l border-slate-800/50 pl-10">
              <div className="flex items-center justify-between mb-8">
                <h2 className="flex items-center gap-2 text-xs font-black text-slate-500 uppercase tracking-[0.2em]">
                  <Clock size={16} className="text-green-500" /> Activity Stream
                </h2>
              </div>
              
              <div className="space-y-10 relative before:absolute before:left-2 before:top-2 before:bottom-2 before:w-px before:bg-slate-900">
                {filteredProjects.map((project, i) => (
                  <div key={i} className="pl-10 relative group">
                    <div className={`absolute left-0 top-1 w-4 h-4 rounded-full bg-slate-950 border-2 transition-all duration-500 group-hover:scale-125 ${lastUpdate === project.project_id + '.md' ? 'border-green-500 shadow-[0_0_20px_rgba(34,197,94,0.4)] bg-green-500' : 'border-blue-500 shadow-[0_0_10px_rgba(59,130,246,0.2)]'}`}></div>
                    
                    <div className="flex justify-between items-start mb-2">
                      <div>
                        <h3 className="font-black text-sm text-slate-100 group-hover:text-blue-400 transition-colors uppercase tracking-tight">{project.project_id}</h3>
                        <div className="text-[10px] text-slate-600 font-bold">{project.date}</div>
                      </div>
                      <span className={`text-[9px] px-1.5 py-0.5 rounded font-black uppercase border ${
                        project.status === 'active' ? 'bg-blue-950/30 text-blue-500 border-blue-900/50' : 
                        'bg-green-950/30 text-green-500 border-green-900/50'
                      }`}>
                        {project.status}
                      </span>
                    </div>

                    <div className="flex items-center gap-3 mt-4">
                      <div className="flex items-center gap-1 text-[10px] text-slate-500 font-bold bg-slate-900/50 px-2 py-1 rounded border border-slate-800/50">
                        <User size={10} />
                        {project.author}
                      </div>
                      <div className={`text-[10px] font-black uppercase tracking-widest ${project.confidence === 'high' ? 'text-green-600' : 'text-yellow-600'}`}>
                        {project.confidence} CF
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          </div>
        ) : (
          /* Map View - FULL SCREEN SYSTEMS MAP */
          <div className="w-full h-full bg-slate-950 overflow-hidden">
            <ForceGraph2D
              ref={fgRef}
              graphData={filteredGraph}
              width={dimensions.width}
              height={dimensions.height}
              nodeLabel="id"
              nodeAutoColorBy="group"
              linkDirectionalParticles={4}
              linkDirectionalParticleSpeed={0.006}
              linkWidth={(link: any) => 1 + Math.min(link.value || 1, 6) * 0.35}
              linkColor={(link: any) => {
                if (link.kind === 'shared_keyword') return 'rgba(34, 197, 94, 0.22)';
                if (link.kind === 'project_keyword') return 'rgba(251, 191, 36, 0.22)';
                return 'rgba(96, 165, 250, 0.18)';
              }}
              onNodeClick={handleNodeClick}
              d3AlphaDecay={0.01}
              d3VelocityDecay={0.1}
              warmupTicks={200}
              onEngineStop={() => {
                if (fgRef.current) {
                  fgRef.current.zoomToFit(400, 50);
                }
              }}
              nodeCanvasObject={(node: any, ctx, globalScale) => {
                const label = node.id;
                const fontSize = 14/globalScale;
                ctx.font = `bold ${fontSize}px "JetBrains Mono", monospace`;
                const textWidth = ctx.measureText(label).width;
                const bckgDimensions = [textWidth, fontSize].map(n => n + fontSize * 0.6);

                const isUpdating = lastUpdate === node.id + (node.group === 'project' ? '.md' : '.jsonl');
                const isSelected = inspectorNode && (inspectorNode.project_id === node.id || inspectorNode.name === node.id);

                // Background
                ctx.fillStyle = isUpdating ? '#22c55e' : (isSelected ? '#2563eb' : (node.group === 'project' ? 'rgba(59, 130, 246, 0.9)' : 'rgba(241, 245, 249, 0.9)'));
                ctx.beginPath();
                ctx.roundRect(node.x - bckgDimensions[0] / 2, node.y - bckgDimensions[1] / 2, bckgDimensions[0], bckgDimensions[1], 4);
                ctx.fill();
                
                // Border
                ctx.lineWidth = (isUpdating || isSelected) ? 4/globalScale : 1/globalScale;
                ctx.strokeStyle = isUpdating ? '#4ade80' : (isSelected ? '#60a5fa' : (node.group === 'project' ? '#60a5fa' : '#cbd5e1'));
                ctx.stroke();

                // Text
                ctx.textAlign = 'center';
                ctx.textBaseline = 'middle';
                ctx.fillStyle = (isUpdating || isSelected || node.group === 'project') ? '#fff' : '#0f172a';
                ctx.fillText(label, node.x, node.y);

                // Icon/Indicator for type
                if (node.type && globalScale > 1.5) {
                   ctx.fillStyle = 'rgba(255,255,255,0.4)';
                   ctx.font = `${fontSize * 0.6}px "JetBrains Mono"`;
                   ctx.fillText(node.type.toUpperCase(), node.x, node.y + bckgDimensions[1] * 0.8);
                }

                node.__bckgDimensions = bckgDimensions;
              }}
              nodePointerAreaPaint={(node: any, color, ctx) => {
                ctx.fillStyle = color;
                const bckgDimensions: any = node.__bckgDimensions;
                bckgDimensions && ctx.fillRect(node.x - bckgDimensions[0] / 2, node.y - bckgDimensions[1] / 2, bckgDimensions[0], bckgDimensions[1]);
              }}
            />
          </div>
        )}

        {/* Inspector Panel */}
        {inspectorNode && (
          <div className="absolute top-4 right-4 w-[450px] bg-slate-900 border border-slate-800 rounded-3xl shadow-[0_20px_80px_-15px_rgba(0,0,0,0.8)] z-[60] flex flex-col max-h-[calc(100%-2rem)] animate-in slide-in-from-right-10 duration-300">
            <div className="p-6 border-b border-slate-800 flex justify-between items-center bg-slate-900/50 rounded-t-3xl">
              <div className="flex items-center gap-3">
                <div className="p-2 bg-blue-600/20 rounded-xl">
                   <Info size={20} className="text-blue-400" />
                </div>
                <span className="text-sm font-black text-slate-300 uppercase tracking-[0.2em]">Node Inspector</span>
              </div>
              <button onClick={() => setInspectorNode(null)} className="p-2 hover:bg-slate-800 rounded-full transition-colors text-slate-500">
                <X size={20} />
              </button>
            </div>
            
            <div className="p-8 overflow-y-auto space-y-8 custom-scrollbar">
              <div>
                <h4 className="text-white font-black text-3xl tracking-tight mb-2 uppercase">{inspectorNode.project_id || inspectorNode.name}</h4>
                <div className="flex items-center gap-3">
                   <span className="text-[10px] text-blue-500 font-black uppercase tracking-[0.2em]">{inspectorNode.metadata?.entity_type || 'Project Artifact'}</span>
                   <span className="w-1.5 h-1.5 rounded-full bg-slate-800"></span>
                   <span className="text-[10px] text-slate-600 font-bold uppercase">{inspectorNode.date || entityUpdatedAt(inspectorNode)}</span>
                </div>
              </div>

              <div className="grid grid-cols-2 gap-4">
                <div className="p-4 bg-slate-950/50 rounded-2xl border border-slate-800/50 shadow-inner">
                  <div className="text-[9px] text-slate-600 font-black uppercase mb-2 tracking-widest">Status / Mode</div>
                  <div className="text-xs text-blue-400 font-black uppercase tracking-tighter">{inspectorNode.status || inspectorNode.metadata?.entity_type}</div>
                </div>
                <div className="p-4 bg-slate-950/50 rounded-2xl border border-slate-800/50 shadow-inner">
                  <div className="text-[9px] text-slate-600 font-black uppercase mb-2 tracking-widest">Confidence</div>
                  <div className="text-xs text-green-500 font-black uppercase tracking-tighter">{inspectorNode.confidence || '100%'}</div>
                </div>
              </div>

              {inspectorNode.metadata?.keywords && (
                <div className="space-y-3">
                  <div className="text-[9px] text-slate-600 font-black uppercase tracking-widest">Semantic Keywords</div>
                  <div className="flex flex-wrap gap-2">
                    {inspectorNode.metadata.keywords.map((k: string, i: number) => (
                       <span key={i} className="px-2 py-1 bg-slate-800/40 rounded-lg text-[10px] font-bold text-slate-400 border border-slate-800">#{k}</span>
                    ))}
                  </div>
                </div>
              )}

              {inspectorNode.facts && (
                <div className="space-y-4">
                  <div className="text-[9px] text-slate-600 font-black uppercase tracking-widest">Observation History</div>
                  <div className="space-y-3">
                    {inspectorNode.facts.map((f: any, i: number) => (
                      <div key={i} className="p-4 bg-slate-950/80 rounded-2xl border border-slate-800/30">
                        <div className="flex justify-between items-center mb-2">
                          <TypeBadge type={f.type} />
                          <span className="text-[9px] text-slate-600 font-bold uppercase">{f.date}</span>
                        </div>
                        <p className="text-xs text-slate-300 leading-relaxed font-medium">{f.observation}</p>
                        <div className="mt-3 flex items-center gap-2 text-[9px] text-slate-500 font-bold opacity-60">
                           <User size={10} /> {f.author} via {f.source}
                           {f.id && (
                             <>
                               <span className="w-1 h-1 rounded-full bg-slate-700"></span>
                               <span>ID {f.id}</span>
                             </>
                           )}
                           {f.supersedes && (
                             <>
                               <span className="w-1 h-1 rounded-full bg-amber-700"></span>
                               <span className="text-amber-400">supersedes {f.supersedes}</span>
                             </>
                           )}
                        </div>
                      </div>
                    ))}
                  </div>
                </div>
              )}

              <div className="pt-6 border-t border-slate-800/50">
                <div className="text-[9px] text-slate-600 font-black uppercase mb-4 tracking-widest">JSONL Raw Protocol</div>
                <pre className="p-5 bg-black/40 rounded-2xl text-[10px] text-blue-300/60 overflow-x-auto whitespace-pre-wrap leading-relaxed shadow-inner border border-slate-900">
                  {JSON.stringify(inspectorNode, null, 2)}
                </pre>
              </div>
            </div>
          </div>
        )}
      </main>

      {/* Footer Info */}
      <footer className="p-3 px-6 border-t border-slate-900 bg-slate-950 text-[9px] font-black text-slate-700 flex justify-between uppercase tracking-[0.3em] shrink-0">
        <div className="flex items-center gap-3">
           <span className="text-blue-600/50">SY-CORE</span>
           Systems Dependency Map Engine v1.3
        </div>
        <div className="flex gap-6 items-center">
          <div className="flex items-center gap-2">
            <div className={`w-1.5 h-1.5 rounded-full ${isLive ? 'bg-green-500 shadow-[0_0_8px_rgba(34,197,94,0.8)] animate-pulse' : 'bg-red-500 shadow-[0_0_8px_rgba(239,68,68,0.8)]'}`}></div>
            SSE Stream {isLive ? 'Active' : 'Offline'}
          </div>
          <div className="px-2 py-0.5 bg-slate-900 rounded border border-slate-800 text-slate-500">{status?.store}</div>
        </div>
      </footer>

      <style>{`
        .custom-scrollbar::-webkit-scrollbar { width: 4px; }
        .custom-scrollbar::-webkit-scrollbar-track { background: transparent; }
        .custom-scrollbar::-webkit-scrollbar-thumb { background: #1e293b; border-radius: 10px; }
        .custom-scrollbar::-webkit-scrollbar-thumb:hover { background: #334155; }
      `}</style>
    </div>
  );
};

export default Dashboard;
