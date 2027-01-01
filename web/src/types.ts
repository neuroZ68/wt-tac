// Exact TypeScript mirror of internal/model/types.go

export type GameModeType = 'nuclear_escalation' | 'air_rb' | 'other';

export interface Vec3 {
  x: number; // East (+km or m per context; paths use km)
  y: number; // Altitude m
  z: number; // North (+km or m)
}

export interface MiniSummary {
  outcome: string;
  team: number;
  teamWon: number;
  durationS: number;
  rank: number;
  totalPlayers: number;
  score: number;
  airKills: number;
  groundKills: number;
  navalKills: number;
  deaths: number;
  crafts: string[];
}

export interface ReplayMeta {
  id: string;
  fileName: string;
  filePath: string;
  fileSizeMB: number;
  modifiedUnix: number;
  modifiedLocal: string;
  sessionHex: string;
  gameType: GameModeType;
  isMirror: boolean;
  level: string;
  mapId: string;
  mapLabel: string;
  battleType: string;
  author: string;
  decoded: boolean;
  summary?: MiniSummary;
  aiStatus?: 'none' | 'pending' | 'analyzed' | string;
  aiGrade?: string;
  aiHeadline?: string;
  aiUpdatedAt?: number;
  aiUserPrompt?: string;
}

export interface ReplayAIPhase {
  title: string;
  startSec: number;
  endSec: number;
  summary: string;
  focusX?: number;
  focusZ?: number;
}

export interface ReplayAIDeathNote {
  timeSec: number;
  timeFmt?: string;
  killer: string;
  weapon: string;
  cause: string;
  fix: string;
  x?: number;
  z?: number;
}

export interface ReplayAIEnemyNote {
  name: string;
  role?: string;
  strategy: string;
  counter: string;
}

export interface ReplayAIAnalysis {
  replayId: string;
  author: string;
  generatedAt: number;
  grade?: string;
  headline: string;
  summary: string;
  keyTakeaways?: string[];
  phases?: ReplayAIPhase[];
  deathReviews?: ReplayAIDeathNote[];
  enemyIntel?: ReplayAIEnemyNote[];
  nextMatchPlan?: string[];
  annotations?: TimelineAnnotation[];
  layers?: CustomLayer[];
}

export interface PendingAIReplay {
  replayId: string;
  fileName: string;
  mapLabel: string;
  gameType: GameModeType;
  reason: 'new_replay' | 'user_requested' | string;
  userPrompt?: string;
  requestedAt: number;
}

export interface ReplayHeader {
  sessionId: number;
  sessionHex: string;
  version: number;
  isServer: boolean;
  difficulty: number;
  difficultyName: string;
  level: string;
  levelSettings: string;
  battleType: string;
  battleClass: string;
  environment: string;
  visibility: string;
  locName: string;
  startTimeUnix: number;
  startTimeLocal: string;
  durationS: number;
  teamWon: number;
  mapId: string;
  mapSpanKm: number;
  gameType: GameModeType;
  isMirror: boolean;
}

export interface PlayerStat {
  playerId: number;
  name: string;
  clanTag: string;
  team: number;
  score: number;
  airKills: number;
  aiKills: number;
  groundKills: number;
  samKills: number;
  navalKills: number;
  assists: number;
  deaths: number;
  missileEvades: number;
  awardDamage: number;
  damageZone: number;
  crafts: string[];
  topWeapons: string[];
}

export interface TrackPoint {
  t: number;
  x: number;
  y: number;
  z: number;
  spd: number;
  clmb: number;
  j?: boolean;
}

export interface FlightTrack {
  entityIndex: number;
  playerId: number;
  playerName: string;
  team: number;
  modelName: string;
  startSec: number;
  endSec: number;
  spawnAltM: number;
  peakAltM: number;
  maxSpeedKmh: number;
  pts: TrackPoint[];
}

export interface KillEvent {
  id: string;
  timeSec: number;
  timeFmt: string;
  killerId: number;
  killerName: string;
  killerTeam: number;
  killerModel: string;
  kx?: number;
  kz?: number;
  kAlt?: number;
  hasKPos?: boolean;
  weapon: string;
  victimId: number;
  victimName: string;
  victimTeam: number;
  victimModel: string;
  vx?: number;
  vz?: number;
  vAlt?: number;
  hasVPos?: boolean;
  slantRangeKm?: number;
  category: 'air' | 'ground' | 'sam' | 'naval' | 'nuke' | string;
}

export interface DamageEvent {
  timeSec: number;
  timeFmt: string;
  variant: string;
  offenderId: number;
  offenderName: string;
  offenderModel: string;
  offendedId: number;
  offendedName: string;
  offendedModel: string;
  causedFire: boolean;
}

export interface AwardEvent {
  timeSec: number;
  timeFmt: string;
  awardName: string;
  playerId: number;
}

export interface ChatMessage {
  timeSec: number;
  timeFmt: string;
  sender: string;
  team: number;
  channel: number;
  message: string;
}

export interface OrdnanceEvent {
  id: string;
  timeSec: number;
  timeFmt: string;
  playerId: number;
  playerName: string;
  team: number;
  craft: string;
  kind: 'bomb' | 'rocket' | 'arh' | string;
  propId: number;
  x: number;
  z: number;
  altM: number;
  spdKmh: number;
  hdgDeg: number;
  estWeapon?: string;
}

export interface NukeBurst {
  timeSec: number;
  timeFmt: string;
  team: number;
  killer: string;
  weapon: string;
  kills: number;
  x?: number;
  z?: number;
}

export interface DeathAuditItem {
  timeSec: number;
  timeFmt: string;
  cat: string; // SHORAD | LR-SAM | AI Ship | Player Air | Crash
  killer: string;
  weapon: string;
  altM: number;
  x?: number;
  z?: number;
}

export interface PlayerReview {
  playerName: string;
  playerId: number;
  outcome: string;
  team: number;
  teamRank: number;
  teamSize: number;
  overallRank: number;
  totalPlayers: number;
  score: number;
  scorePerMin: number;
  activeMin: number;
  lateJoin: boolean;
  airKills: number;
  groundKills: number;
  samKills: number;
  navalKills: number;
  deaths: number;
  missileEvades: number;
  peakAltM: number;
  maxSpeedKmh: number;
  avgKillRangeKm: number;
  maxKillRangeKm: number;
  weaponKills: Record<string, number>;
  deathByCat: Record<string, number>;
  deathsDetail: DeathAuditItem[];
  nukes: NukeBurst[];
  awardsSummary: Record<string, number>;
  coachingNotes: string[];
}

export interface Hotspot {
  x: number;
  z: number;
  r: number;
  count: number;
  intensity: number;
  label: string;
}

export interface EnemyPlayerProfile {
  name: string;
  team: number;
  score: number;
  airKills: number;
  groundKills: number;
  navalKills: number;
  deaths: number;
  crafts: string[];
  topWeapons: string[];
  peakAltM: number;
  avgKillRngKm: number;
  playstyle: string;
}

export interface EnemyTeamAnalysis {
  enemyTeam: number;
  topAirKillers: EnemyPlayerProfile[];
  topGroundKillers: EnemyPlayerProfile[];
  spawnCenterX: number;
  spawnCenterZ: number;
  avgPeakAltM: number;
  climbBearingDeg: number;
  avgBvrLethalKm: number;
  maxBvrLethalKm: number;
  furballHotspots: Hotspot[];
  openingStrategy: string;
  counterTactics: string[];
}

export interface DecodedMatch {
  meta: ReplayMeta;
  header: ReplayHeader;
  players: PlayerStat[];
  tracks: FlightTrack[];
  kills: KillEvent[];
  damages: DamageEvent[];
  awards: AwardEvent[];
  chat: ChatMessage[];
  ordnance: OrdnanceEvent[];
  nukes: NukeBurst[];
  review: PlayerReview;
  enemy: EnemyTeamAnalysis;
  aiAnalysis?: ReplayAIAnalysis | null;
  carveErrors: number;
  clientNotes: string[];
}

export interface MatchTrendPoint {
  id: string;
  startLocal: string;
  gameType: GameModeType;
  mapLabel: string;
  outcome: string;
  team: number;
  score: number;
  spm: number;
  airKills: number;
  groundKills: number;
  samKills: number;
  navalKills: number;
  deaths: number;
  evades: number;
  nukeKills: number;
  deathByCat: Record<string, number>;
  crafts: string[];
}

export interface TrendsReport {
  matchCount: number;
  winRatePct: number;
  totalScore: number;
  totalKills: number;
  totalDeaths: number;
  weaponTotals: Record<string, number>;
  deathTotals: Record<string, number>;
  deathAlts: DeathAuditItem[];
  killRangesKm: number[];
  points: MatchTrendPoint[];
}

// Nuclear Escalation & Map Data Models

export interface SubUnitOffset {
  dxM: number;
  dzM: number;
  role: 'L' | 'T' | 'S' | 'C' | 'A' | string;
  name?: string;
  rangeKm?: number;
}

export interface SamSite {
  key: string;
  id: string;
  lbl: string;
  sys: string;
  team: number;
  isLong: boolean;
  randRot?: boolean;
  x: number;
  z: number;
  y: number;
  g: string;
  kp: number;
  cov: string;
  covN: number;
  rangeKm: number;
  subs: SubUnitOffset[];
}

export interface BaseTarget {
  key: string;
  id: string;
  lbl: string;
  kind: string;
  team: number;
  x: number;
  z: number;
  y: number;
  g: string;
  kp: number;
  aa: string;
  subs?: SubUnitOffset[];
}

export interface AewRadar {
  key: string;
  id: string;
  lbl: string;
  cls: string;
  team: number;
  x: number;
  z: number;
  y: number;
  g: string;
  kp: number;
}

export interface ShipUnit {
  key: string;
  name: string;
  cls: string;
  role: string;
  team: number;
  x: number;
  z: number;
  g: string;
  kp: number;
  rangeKm: number;
  route?: [number, number][];
}

export interface AirfieldSite {
  id: string;
  lbl: string;
  team: number;
  car: boolean;
  x: number;
  z: number;
  g: string;
  kp: number;
  runway?: [number, number][];
  aa?: string;
  subs?: SubUnitOffset[];
}

export interface ConvoyLane {
  name: string;
  team: number;
  pts: [number, number][];
}

export interface UnitSpec {
  unit_class: string;
  display_name?: string;
  unit_type: string;
  target_channels: number | null;
  nominal_range_m: number;
  max_range_m: number;
  ai_engagement_range_m: number;
  max_speed_kph: number;
  reload_seconds: number;
  ammo_count: number;
  raw?: unknown;
}

export interface NEMapBundle {
  mapId: string;
  label: string;
  mirror: boolean;
  dataVersion?: string;
  minKm: number;
  spanKm: number;
  waterM: number;
  maxElevM: number;
  imageUrl: string;
  topoUrl: string;
  roadsUrl: string;
  heightUrl?: string;
  heightMetaUrl?: string;
  sams: SamSite[];
  bases: BaseTarget[];
  aews: AewRadar[];
  ships: ShipUnit[];
  airfields: AirfieldSite[];
  convoys: ConvoyLane[];
}

// Strategy & Pathfinder Models

export interface WeaponCapability {
  kind: string;
  label: string;
  maxCount: number;
  minRangeKm: number;
  maxRangeKm: number;
  optAltM: number;
  speedMs: number;
  examples?: string[];
}

export interface AircraftProfile {
  id: string;
  name: string;
  shortName: string;
  nation: string;
  br: number;
  groundBr?: number;
  rank: number;
  roleClass: 'fighter' | 'strike' | 'bomber' | string;
  maxSpeedKmh: number;
  cruiseSpeedKmh: number;
  hasRadar: boolean;
  hasRwr: boolean;
  hasTgp: boolean;
  hasCcrp: boolean;
  hasCcip: boolean;
  hasFlares: boolean;
  weapons: WeaponCapability[];
  tags?: string[];
}

export interface AircraftPlaybook {
  aircraft: AircraftProfile;
  brBracket: string;
  bestNeMissions: string[];
  airRbOpening: string;
  climbAltM: number;
  engagementKm: string;
  strengths: string[];
  watchouts: string[];
  recommendedOps: string[];
}

export type MissionType =
  | 'sead'
  | 'sead_multi'
  | 'ewr_snipe'
  | 'interdiction'
  | 'cas_convoy'
  | 'naval_strike'
  | 'tactical_nuke'
  | 'cap_cover'
  | 'sead_jsow'
  | 'sead_2site'
  | 'sead_arm'
  | 'b61_nuke';

export interface PlanRequest {
  mapId: string;
  mirror: boolean;
  myTeam: number;
  mission: MissionType;
  spawnAfId?: string;
  targetKey?: string;
  secondaryKey?: string;
  aircraftId?: string;
  aircraftBr?: number;
  loadoutKind?: string;
  cruiseAltM?: number;
  speedKmh?: number;
  killedIds?: string[];
}

export interface RouteWaypoint {
  index: number;
  name: string;
  phase: 'takeoff' | 'ingress' | 'popup' | 'launch' | 'egress' | 'rtb' | 'patrol' | string;
  x: number;
  z: number;
  altM: number;
  elevM: number;
  grid: string;
  hdgDeg: number;
  legKm: number;
  minSamKm: number;
  note?: string;
}

export interface RouteAudit {
  shoradCrossings: number;
  lrSamLosSteps: number;
  shipLosSteps: number;
  minSamClearKm: number;
  closestThreat: string;
  terrainMaskedPct: number;
  warnings: string[];
}

export interface RoutePlan {
  id: string;
  mapId: string;
  mirror: boolean;
  myTeam: number;
  mission: MissionType;
  author?: string;
  aircraftId?: string;
  aircraftName?: string;
  aircraftBr?: number;
  aircraftNation?: string;
  loadoutKind?: string;
  loadoutLabel?: string;
  weaponExamples?: string[];
  suitability?: 'optimal' | 'viable' | 'high_risk' | string;
  suitabilityNote?: string;
  title: string;
  summary: string;
  spawnAf: AirfieldSite;
  targetLabel: string;
  targetGrid: string;
  tx: number;
  tz: number;
  partnerLabel?: string;
  px?: number;
  pz?: number;
  waypoints: RouteWaypoint[];
  launchX: number;
  launchZ: number;
  launchGrid: string;
  launchBearingDeg: number;
  standoffKm: number;
  totalDistKm: number;
  missileTofSec: number;
  recAltM: number;
  recSpeedKmh: number;
  audit: RouteAudit;
  steps: string[];
}

export interface LOSGridResponse {
  mapId: string;
  mirror: boolean;
  enemyTeam: number;
  altM: number;
  gridSize: number;
  cells: string | number[];
}

export interface MapProbeRequest {
  mapId: string;
  mirror: boolean;
  myTeam: number;
  altM: number;
  endAltM?: number;
  x: number;
  z: number;
  x1?: number;
  z1?: number;
  hasEnd?: boolean;
  killedIds?: string[];
}

export interface MapProbeResponse {
  elevM: number;
  endElevM?: number;
  aglM: number;
  grid: string;
  kp: number;
  inShorad: boolean;
  lrSamLosCount: number;
  shipLosCount: number;
  nearestThreat?: string;
  nearestThreatKm?: number;
  exposedBy?: string[];
  distKm?: number;
  bearingDeg?: number;
  directLos?: boolean;
  peakTerrainM?: number;
  peakXKm?: number;
  peakZKm?: number;
  shoradCrossings?: number;
  lrSamLosSteps?: number;
  shipLosSteps?: number;
  terrainMaskedPct?: number;
}

// Live War Thunder Port 8111 Telemetry

export interface LiveObj {
  type: string;
  color: string;
  icon: string;
  blink?: number;
  cat?: string;
  side?: 'player' | 'friendly' | 'squad' | 'enemy' | string;
  x: number;
  y: number;
  dx?: number;
  dy?: number;
  hdgDeg?: number;
  xKm?: number;
  zKm?: number;
  sxKm?: number;
  szKm?: number;
  exKm?: number;
  ezKm?: number;
}

export interface LiveBanditBRA {
  icon: string;
  bearingDeg: number;
  rangeKm: number;
  headingDeg: number;
  xKm: number;
  zKm: number;
}

export interface LiveSPI {
  xKm: number;
  zKm: number;
  grid?: string;
  targetKey?: string;
  targetLabel?: string;
  targetKind?: 'sam' | 'aew' | 'base' | 'ship' | string;
  targetXKm?: number;
  targetZKm?: number;
  subRole?: string;
  subLabel?: string;
  subXKm?: number;
  subZKm?: number;
  distM: number;
  dxM: number;
  dzM: number;
  bearingDeg: number;
  bearingCard?: string;
  quality: 'dead_on' | 'close' | 'offset' | 'free' | string;
  rotationLocked?: boolean;
}

export interface SamRotationLock {
  siteKey: string;
  siteLabel?: string;
  locked: boolean;
  source: 'auto_8111' | 'manual' | 'unlocked' | string;
  confidence?: 'high' | 'medium' | 'manual' | string;
  deltaDeg: number;
  errorM: number;
  matchedObs: number;
  lockedAtMs?: number;
  updatedAtMs?: number;
}

export interface LiveHotSam {
  siteKey: string;
  siteLabel: string;
  system: string;
  xKm: number;
  zKm: number;
  kills: number;
  intercepts: number;
  lastTimeSec: number;
  lastVictim?: string;
  confidence: 'high' | 'medium' | 'low' | string;
}

export interface LiveSamDeath {
  id: number;
  timeSec: number;
  killerSystem: string;
  victim: string;
  craft?: string;
  xKm?: number;
  zKm?: number;
  hasPos: boolean;
  siteKey?: string;
  siteLabel?: string;
  distKm?: number;
  confidence: 'high' | 'medium' | 'low' | string;
  isPlayer?: boolean;
  msg: string;
}

export interface LiveHudEvent {
  id: number;
  timeSec: number;
  kind: 'sam_kill_air' | 'sam_destroyed' | 'sam_intercept' | string;
  component?: 'radar' | 'launcher' | 'cover' | string;
  actor?: string;
  target?: string;
  system?: string;
  siteKey?: string;
  siteLabel?: string;
  msg: string;
}

export interface LiveSamStatus {
  siteKey: string;
  siteLabel: string;
  system: string;
  grid: string;
  xKm: number;
  zKm: number;
  status: 'hot' | 'alive' | 'degraded' | 'dead' | 'unknown' | string;
  radarsTotal: number;
  radarsKilled: number;
  launchersTotal: number;
  launchersKilled: number;
  coverTotal: number;
  coverKilled: number;
  kills: number;
  intercepts: number;
  spottedLive: boolean;
  lastActiveSec?: number;
  lastActiveAgeSec?: number;
  coverHot?: boolean;
  coverLastActiveSec?: number;
  statusReason?: string;
  lastEvent?: string;
  confidence?: 'high' | 'medium' | 'low' | 'extinct' | string;
  rotation?: SamRotationLock;
}

export interface LiveSamSystemSummary {
  system: string;
  sitesTotal: number;
  hotCount: number;
  aliveCount: number;
  degradedCount: number;
  deadCount: number;
  radarsTotal?: number;
  radarsKilled: number;
  radarsRemaining?: number;
  unattributedRadarsKilled?: number;
  launchersKilled: number;
  coverKilled: number;
}

export interface LiveAewStatus {
  siteKey: string;
  siteLabel: string;
  grid: string;
  xKm: number;
  zKm: number;
  status: 'alive' | 'dead' | 'unknown' | string;
  spottedLive: boolean;
  lastActiveSec?: number;
  lastEvent?: string;
  confidence?: 'high' | 'medium' | 'extinct' | string;
}

export interface PoiGuideState {
  active: boolean;
  siteKey: string;
  activeSubId: string;
  completedSubIds: string[];
  weaponId: string;
  customRadiusM?: number;
  autoZoom: boolean;
  audioTone: boolean;
  simSpi?: { xKm: number; zKm: number } | null;
}

export interface LiveState {
  connected: boolean;
  inMatch: boolean;
  mapMinKm: number;
  mapMaxKm: number;
  mapSpanKm: number;
  detectedMapId?: string;
  detectedMirror?: boolean;
  detectedMyTeam?: number;
  detectedMapName?: string;
  detectedMode?: 'nuclear_escalation' | 'live_wt' | string;
  matchSignature?: string;
  playerCraft?: string;
  enemyCounts?: Record<string, number>;
  nearestBandit?: LiveBanditBRA | null;
  spi?: LiveSPI | null;
  hotSams?: Record<string, LiveHotSam>;
  samStatuses?: Record<string, LiveSamStatus>;
  samRotations?: Record<string, SamRotationLock>;
  samSystemSummary?: LiveSamSystemSummary[];
  aewStatuses?: Record<string, LiveAewStatus>;
  aewKillsTotal?: number;
  hudClockSec?: number;
  liveDeaths?: LiveSamDeath[];
  hudFeed?: LiveHudEvent[];
  playerXKm: number;
  playerZKm: number;
  altM: number;
  iasKmh: number;
  tasKmh: number;
  mach: number;
  headingDeg: number;
  climbMs: number;
  fuelKg: number;
  objects: LiveObj[];
  updatedAt: number;
  logSessionId?: string;
  matchSeq?: number;
  resumedSession?: boolean;
}

export interface LiveLogSessionMeta {
  id: string;
  startedAtMs: number;
  updatedAtMs: number;
  endedAtMs?: number;
  active: boolean;
  mapId?: string;
  mapName?: string;
  mirror?: boolean;
  myTeam?: number;
  craft?: string;
  hudClockSec?: number;
  tickCount: number;
  hudEventCount: number;
  lastSeq: number;
  segments: number;
  prunedSegments?: number;
  resumedCount?: number;
  sizeBytes: number;
}

export interface LiveLogStatus {
  enabled: boolean;
  logDir: string;
  maxMB: number;
  maxBytes: number;
  usedBytes: number;
  usedMB: number;
  usagePct: number;
  sessionCount: number;
  activeSessionId?: string;
  resumedSession?: boolean;
  hasCheckpoint: boolean;
  prunedFiles: number;
  prunedBytes: number;
  lastPrunedAtMs?: number;
  sessions: LiveLogSessionMeta[];
}

// Agentic Dynamic UI & Custom Layer Primitives

export interface MapShape {
  id: string;
  kind: 'polyline' | 'polygon' | 'circle' | 'sector' | 'marker' | 'heatmap' | string;
  label?: string;
  color?: string;
  fillColor?: string;
  lineWidth?: number;
  dashed?: boolean;
  arrows?: boolean;
  points?: [number, number][];
  x?: number;
  z?: number;
  radiusKm?: number;
  headingDeg?: number;
  spreadDeg?: number;
  intensity?: number;
  icon?: 'star' | 'triangle' | 'diamond' | 'target' | 'alert' | 'plane' | string;
  tooltip?: string;
  timestampSec?: number;
  jumpOnClick?: boolean;
}

export interface CustomLayer {
  id: string;
  name: string;
  visible: boolean;
  opacity: number;
  zIndex: number;
  author: string;
  scope?: 'tactical' | 'replay' | 'both' | string;
  updatedAt: number;
  shapes: MapShape[];
}

export interface CustomWidget {
  id: string;
  title: string;
  type: 'kpi_grid' | 'chart' | 'table' | 'markdown' | string;
  placement: 'sidebar' | 'drawer' | 'bottom' | string;
  order: number;
  data: unknown;
  updatedAt: number;
}

export interface TimelineAnnotation {
  id: string;
  tSec: number;
  label: string;
  color?: string;
  kind?: 'sead' | 'nuke' | 'bvr' | 'danger' | 'note' | string;
  x?: number;
  z?: number;
  note?: string;
}

export interface MCPEvent {
  ts: number;
  tool: string;
  summary: string;
}

export interface CameraState {
  cx: number;
  cz: number;
  zoom: number;
  followPlayerId?: number;
}

export interface LayerToggles {
  sams: boolean;
  friendly: boolean;
  bases: boolean;
  aew: boolean;
  ships: boolean;
  convoys: boolean;
  rings: boolean;
  wtImg: boolean;
  topo: boolean;
  topoAlpha: number;
  roads: boolean;
  los: boolean;
  losAltM: number;
  grid: boolean;
  padSplash: boolean;
  route: boolean;
  live8111: boolean;
  liveEnemyAirColor?: string;
  liveEnemyAirShape?: 'jet' | 'chevron' | 'triangle' | 'diamond' | string;
  liveFriendlyAirColor?: string;
  liveGroundEnemyColor?: string;
  liveGroundShape?: 'square' | 'diamond' | 'circle' | string;
  liveShowVectors?: boolean;
  liveVectorLenPx?: number;
  liveShowFriendlyGround?: boolean;
  liveAutoSync?: boolean;
  liveFollowPlayer?: boolean;
  liveOwnshipRings?: boolean;
  liveShowAA?: boolean;
  liveShowWarehouses?: boolean;
  liveShowStrongholds?: boolean;
  liveShowShips?: boolean;
  liveShowArmor?: boolean;
}

export interface ReplayControlState {
  replayId?: string;
  playing: boolean;
  currentTimeSec: number;
  speed: number;
  focusPlayerId?: number;
  filterTeam: number; // 0=all, 1=T1, 2=T2
  showFullTrail: boolean;
  showLabels: boolean;
  showOrdnance: boolean;
  showHotspots: boolean;
  hiddenPlayers?: number[];
  labelMode?: 'smart' | 'focus' | 'all' | 'off' | string;
  trailWindowSec?: number; // 0 (off) | 60 | 90 | 180 | -1 (full sortie)
  showVectors?: boolean;
  showKills?: boolean;
  showNukes?: boolean;
  showSams?: boolean;
  showRings?: boolean;
  showAirfields?: boolean;
  showBases?: boolean;
  showGrid?: boolean;
  showTopo?: boolean;
  topoAlpha?: number;
  showRoads?: boolean;
  showAiLayers?: boolean;
  munitionMode?: 'all' | 'player' | 'lethal_all' | 'lethal_me' | 'lethal_enemy' | 'off' | string;
  munitionTypes?: string[];
  showBallisticArcs?: boolean;
  showMunitionLabels?: boolean;
  viewMode?: '2d' | '3d' | string;
  camera3DMode?: 'orbit' | 'chase' | 'iso' | string;
  elevScale?: number;
}

export type ActiveViewType = 'tactical' | 'replay' | 'library' | 'trends' | 'live';
export type ThemeType = 'dark' | 'tacview' | 'light';

export interface UIState {
  version: number;
  activeView: ActiveViewType | string;
  theme: ThemeType | string;
  mapId: string;
  mirror: boolean;
  myTeam: number;
  camera: CameraState;
  layers: LayerToggles;
  killedIds: string[];
  selectedAfId?: string;
  selectedTargetKey?: string;
  selectedAircraftId?: string;
  selectedLoadout?: string;
  activeMission: MissionType;
  activePlan?: RoutePlan | null;
  replayControl: ReplayControlState;
  customLayers: Record<string, CustomLayer>;
  customWidgets: Record<string, CustomWidget>;
  timelineAnnotations: TimelineAnnotation[];
  mcpLog: MCPEvent[];
}

export interface WSMessage {
  type: 'state_sync' | 'dispatch' | 'toast' | 'replay_indexed' | 'live_update' | string;
  payload: unknown;
}

export interface ToastItem {
  id: string;
  title: string;
  message: string;
  level: 'info' | 'success' | 'warn' | 'error';
  ts: number;
}

export interface NetworkAddress {
  ip: string;
  iface: string;
  kind: 'lan' | 'vpn' | 'virtual' | string;
  url: string;
  mcpUrl: string;
  sseUrl: string;
  recommended: boolean;
}

export interface NetworkInfo {
  bindHost: string;
  lanEnabled: boolean;
  port: number;
  hostname: string;
  primaryIp: string;
  primaryUrl: string;
  primaryMcpUrl: string;
  primarySseUrl: string;
  localUrl: string;
  tokenRequired: boolean;
  addresses: NetworkAddress[];
  firewallCommand: string;
  firewallStatus?: 'allowed' | 'not_configured' | 'unknown' | string;
  firewallCanAutoEnable?: boolean;
}

export interface UpdateStatus {
  currentVersion: string;
  latestVersion?: string;
  updateAvailable: boolean;
  releaseName?: string;
  releaseNotes?: string;
  releaseUrl?: string;
  publishedAt?: string;
  assetName?: string;
  assetUrl?: string;
  assetSize?: number;
  installMode: string;
  canAutoInstall: boolean;
  state: 'idle' | 'checking' | 'available' | 'downloading' | 'verifying' | 'installing' | 'restarting' | 'up_to_date' | 'error' | string;
  progressPct: number;
  error?: string;
  checkedAt?: number;
}

export interface AIConfigPublic {
  provider: 'openrouter' | 'openai' | 'anthropic' | 'ollama' | 'custom' | string;
  baseUrl: string;
  model: string;
  hasApiKey: boolean;
  apiKeyPreview?: string;
  source: 'saved' | 'env' | 'none' | string;
}

export interface AIChatToolCall {
  tool: string;
  summary: string;
  isError: boolean;
}

export interface AIChatMessage {
  role: 'user' | 'assistant';
  content: string;
  toolCalls?: AIChatToolCall[];
  ts?: number;
}

export interface LiveBriefing {
  connected: boolean;
  inMatch: boolean;
  detectedMapId?: string;
  detectedMapName?: string;
  detectedMyTeam?: number;
  hudClockSec?: number;
  playerCraft?: string;
  altM?: number;
  mach?: number;
  headingDeg?: number;
  summaryText: string;
  updatedAt?: number;
}
