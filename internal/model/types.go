package model

// Match & Replay Analytics Models

type GameModeType string

const (
	ModeNuclearEscalation GameModeType = "nuclear_escalation"
	ModeAirRB             GameModeType = "air_rb"
	ModeOther             GameModeType = "other"
)

type Vec3 struct {
	X float64 `json:"x"` // East (+km or m per context; paths use km)
	Y float64 `json:"y"` // Altitude m
	Z float64 `json:"z"` // North (+km or m)
}

type ReplayMeta struct {
	ID            string       `json:"id"`
	FileName      string       `json:"fileName"`
	FilePath      string       `json:"filePath"`
	FileSizeMB    float64      `json:"fileSizeMB"`
	ModifiedUnix  int64        `json:"modifiedUnix"`
	ModifiedLocal string       `json:"modifiedLocal"`
	SessionHex    string       `json:"sessionHex"`
	GameType      GameModeType `json:"gameType"`
	IsMirror      bool         `json:"isMirror"`
	Level         string       `json:"level"`
	MapID         string       `json:"mapId"`
	MapLabel      string       `json:"mapLabel"`
	BattleType    string       `json:"battleType"`
	Author        string       `json:"author"`
	Decoded       bool         `json:"decoded"`
	Summary       *MiniSummary `json:"summary,omitempty"`
	AIStatus      string       `json:"aiStatus,omitempty"` // "" | "none" | "pending" | "analyzed"
	AIGrade       string       `json:"aiGrade,omitempty"`
	AIHeadline    string       `json:"aiHeadline,omitempty"`
	AIUpdatedAt   int64        `json:"aiUpdatedAt,omitempty"`
	AIUserPrompt  string       `json:"aiUserPrompt,omitempty"`
}

type ReplayAIPhase struct {
	Title    string   `json:"title"`
	StartSec float64  `json:"startSec"`
	EndSec   float64  `json:"endSec"`
	Summary  string   `json:"summary"`
	FocusXKm *float64 `json:"focusX,omitempty"`
	FocusZKm *float64 `json:"focusZ,omitempty"`
}

type ReplayAIDeathNote struct {
	TimeSec float64  `json:"timeSec"`
	TimeFmt string   `json:"timeFmt,omitempty"`
	Killer  string   `json:"killer"`
	Weapon  string   `json:"weapon"`
	Cause   string   `json:"cause"`
	Fix     string   `json:"fix"`
	XKm     *float64 `json:"x,omitempty"`
	ZKm     *float64 `json:"z,omitempty"`
}

type ReplayAIEnemyNote struct {
	Name     string `json:"name"`
	Role     string `json:"role,omitempty"`
	Strategy string `json:"strategy"`
	Counter  string `json:"counter"`
}

type ReplayAIAnalysis struct {
	ReplayID      string               `json:"replayId"`
	Author        string               `json:"author"`
	GeneratedAt   int64                `json:"generatedAt"`
	Grade         string               `json:"grade,omitempty"`
	Headline      string               `json:"headline"`
	Summary       string               `json:"summary"`
	KeyTakeaways  []string             `json:"keyTakeaways,omitempty"`
	Phases        []ReplayAIPhase      `json:"phases,omitempty"`
	DeathReviews  []ReplayAIDeathNote  `json:"deathReviews,omitempty"`
	EnemyIntel    []ReplayAIEnemyNote  `json:"enemyIntel,omitempty"`
	NextMatchPlan []string             `json:"nextMatchPlan,omitempty"`
	Annotations   []TimelineAnnotation `json:"annotations,omitempty"`
	Layers        []CustomLayer        `json:"layers,omitempty"`
}

type PendingAIReplay struct {
	ReplayID    string       `json:"replayId"`
	FileName    string       `json:"fileName"`
	MapLabel    string       `json:"mapLabel"`
	GameType    GameModeType `json:"gameType"`
	Reason      string       `json:"reason"` // "new_replay" | "user_requested"
	UserPrompt  string       `json:"userPrompt,omitempty"`
	RequestedAt int64        `json:"requestedAt"`
}

type MiniSummary struct {
	Outcome    string   `json:"outcome"`
	Team       int      `json:"team"`
	TeamWon    int      `json:"teamWon"`
	DurationS  float64  `json:"durationS"`
	Rank       int      `json:"rank"`
	TotalPlayers int    `json:"totalPlayers"`
	Score      int      `json:"score"`
	AirKills   int      `json:"airKills"`
	GroundKills int     `json:"groundKills"`
	NavalKills int      `json:"navalKills"`
	Deaths     int      `json:"deaths"`
	Crafts     []string `json:"crafts"`
}

type ReplayHeader struct {
	SessionID      uint64 `json:"sessionId"`
	SessionHex     string `json:"sessionHex"`
	Version        int32  `json:"version"`
	IsServer       bool   `json:"isServer"`
	Difficulty     byte   `json:"difficulty"`
	DifficultyName string `json:"difficultyName"`
	Level          string `json:"level"`
	LevelSettings  string `json:"levelSettings"`
	BattleType     string `json:"battleType"`
	BattleClass    string `json:"battleClass"`
	Environment    string `json:"environment"`
	Visibility     string `json:"visibility"`
	LocName        string `json:"locName"`
	StartTimeUnix  uint32 `json:"startTimeUnix"`
	StartTimeLocal string `json:"startTimeLocal"`
	DurationS      float64 `json:"durationS"`
	TeamWon        int    `json:"teamWon"`
	MapID          string `json:"mapId"`
	MapSpanKm      float64 `json:"mapSpanKm"`
	GameType       GameModeType `json:"gameType"`
	IsMirror       bool   `json:"isMirror"`
}

type PlayerStat struct {
	PlayerID    uint64   `json:"playerId"`
	Name        string   `json:"name"`
	ClanTag     string   `json:"clanTag"`
	Team        int      `json:"team"`
	Score       int      `json:"score"`
	AirKills    int      `json:"airKills"`
	AIKills     int      `json:"aiKills"`
	GroundKills int      `json:"groundKills"`
	SAMKills    int      `json:"samKills"`
	NavalKills  int      `json:"navalKills"`
	Assists     int      `json:"assists"`
	Deaths      int      `json:"deaths"`
	MissileEvades int    `json:"missileEvades"`
	AwardDamage int      `json:"awardDamage"`
	DamageZone  int      `json:"damageZone"`
	Crafts      []string `json:"crafts"`
	TopWeapons  []string `json:"topWeapons"`
}

// TrackPoint: [tSec, xKm, altM, zKm, speedKmh, climbMs, jumpFlag]
type TrackPoint struct {
	T        float64 `json:"t"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Z        float64 `json:"z"`
	SpeedKmh float64 `json:"spd"`
	ClimbMs  float64 `json:"clmb"`
	Jump     bool    `json:"j,omitempty"`
}

type FlightTrack struct {
	EntityIndex uint32       `json:"entityIndex"`
	PlayerID    uint64       `json:"playerId"`
	PlayerName  string       `json:"playerName"`
	Team        int          `json:"team"`
	ModelName   string       `json:"modelName"`
	StartSec    float64      `json:"startSec"`
	EndSec      float64      `json:"endSec"`
	SpawnAltM   float64      `json:"spawnAltM"`
	PeakAltM    float64      `json:"peakAltM"`
	MaxSpeedKmh float64      `json:"maxSpeedKmh"`
	Points      []TrackPoint `json:"pts"`
}

type KillEvent struct {
	ID           string  `json:"id"`
	TimeSec      float64 `json:"timeSec"`
	TimeFmt      string  `json:"timeFmt"`
	KillerID     uint64  `json:"killerId"`
	KillerName   string  `json:"killerName"`
	KillerTeam   int     `json:"killerTeam"`
	KillerModel  string  `json:"killerModel"`
	KillerXKm    float64 `json:"kx,omitempty"`
	KillerZKm    float64 `json:"kz,omitempty"`
	KillerAltM   float64 `json:"kAlt,omitempty"`
	HasKillerPos bool    `json:"hasKPos,omitempty"`
	Weapon       string  `json:"weapon"`
	VictimID     uint64  `json:"victimId"`
	VictimName   string  `json:"victimName"`
	VictimTeam   int     `json:"victimTeam"`
	VictimModel  string  `json:"victimModel"`
	VictimXKm    float64 `json:"vx,omitempty"`
	VictimZKm    float64 `json:"vz,omitempty"`
	VictimAltM   float64 `json:"vAlt,omitempty"`
	HasVictimPos bool    `json:"hasVPos,omitempty"`
	SlantRangeKm float64 `json:"slantRangeKm,omitempty"`
	Category     string  `json:"category"` // air | ground | sam | naval | nuke
}

type DamageEvent struct {
	TimeSec       float64 `json:"timeSec"`
	TimeFmt       string  `json:"timeFmt"`
	Variant       string  `json:"variant"`
	OffenderID    uint64  `json:"offenderId"`
	OffenderName  string  `json:"offenderName"`
	OffenderModel string  `json:"offenderModel"`
	OffendedID    uint64  `json:"offendedId"`
	OffendedName  string  `json:"offendedName"`
	OffendedModel string  `json:"offendedModel"`
	CausedFire    bool    `json:"causedFire"`
}

type AwardEvent struct {
	TimeSec   float64 `json:"timeSec"`
	TimeFmt   string  `json:"timeFmt"`
	AwardName string  `json:"awardName"`
	PlayerID  uint64  `json:"playerId"`
}

type ChatMessage struct {
	TimeSec float64 `json:"timeSec"`
	TimeFmt string  `json:"timeFmt"`
	Sender  string  `json:"sender"`
	Team    int     `json:"team"`
	Channel int     `json:"channel"`
	Message string  `json:"message"`
}

type OrdnanceEvent struct {
	ID         string  `json:"id"`
	TimeSec    float64 `json:"timeSec"`
	TimeFmt    string  `json:"timeFmt"`
	PlayerID   uint64  `json:"playerId"`
	PlayerName string  `json:"playerName"`
	Team       int     `json:"team"`
	Craft      string  `json:"craft"`
	Kind       string  `json:"kind"` // bomb | rocket | arh
	PropID     uint32  `json:"propId"`
	XKm        float64 `json:"x"`
	ZKm        float64 `json:"z"`
	AltM       float64 `json:"altM"`
	SpeedKmh   float64 `json:"spdKmh"`
	HeadingDeg float64 `json:"hdgDeg"`
	EstWeapon  string  `json:"estWeapon,omitempty"`
}

type NukeBurst struct {
	TimeSec float64 `json:"timeSec"`
	TimeFmt string  `json:"timeFmt"`
	Team    int     `json:"team"`
	Killer  string  `json:"killer"`
	Weapon  string  `json:"weapon"`
	Kills   int     `json:"kills"`
	XKm     float64 `json:"x,omitempty"`
	ZKm     float64 `json:"z,omitempty"`
}

type DeathAuditItem struct {
	TimeSec float64 `json:"timeSec"`
	TimeFmt string  `json:"timeFmt"`
	Cat     string  `json:"cat"` // SHORAD | LR-SAM | AI Ship | Player Air | Crash
	Killer  string  `json:"killer"`
	Weapon  string  `json:"weapon"`
	AltM    float64 `json:"altM"`
	XKm     float64 `json:"x,omitempty"`
	ZKm     float64 `json:"z,omitempty"`
}

type PlayerReview struct {
	PlayerName     string            `json:"playerName"`
	PlayerID       uint64            `json:"playerId"`
	Outcome        string            `json:"outcome"`
	Team           int               `json:"team"`
	TeamRank       int               `json:"teamRank"`
	TeamSize       int               `json:"teamSize"`
	OverallRank    int               `json:"overallRank"`
	TotalPlayers   int               `json:"totalPlayers"`
	Score          int               `json:"score"`
	ScorePerMin    float64           `json:"scorePerMin"`
	ActiveMin      float64           `json:"activeMin"`
	LateJoin       bool              `json:"lateJoin"`
	AirKills       int               `json:"airKills"`
	GroundKills    int               `json:"groundKills"`
	SAMKills       int               `json:"samKills"`
	NavalKills     int               `json:"navalKills"`
	Deaths         int               `json:"deaths"`
	MissileEvades  int               `json:"missileEvades"`
	PeakAltM       float64           `json:"peakAltM"`
	MaxSpeedKmh    float64           `json:"maxSpeedKmh"`
	AvgKillRangeKm float64           `json:"avgKillRangeKm"`
	MaxKillRangeKm float64           `json:"maxKillRangeKm"`
	WeaponKills    map[string]int    `json:"weaponKills"`
	DeathByCat     map[string]int    `json:"deathByCat"`
	DeathsDetail   []DeathAuditItem  `json:"deathsDetail"`
	Nukes          []NukeBurst       `json:"nukes"`
	AwardsSummary  map[string]int    `json:"awardsSummary"`
	CoachingNotes  []string          `json:"coachingNotes"`
}

type Hotspot struct {
	XKm       float64 `json:"x"`
	ZKm       float64 `json:"z"`
	RadiusKm  float64 `json:"r"`
	Count     int     `json:"count"`
	Intensity float64 `json:"intensity"`
	Label     string  `json:"label"`
}

type EnemyPlayerProfile struct {
	Name        string   `json:"name"`
	Team        int      `json:"team"`
	Score       int      `json:"score"`
	AirKills    int      `json:"airKills"`
	GroundKills int      `json:"groundKills"`
	NavalKills  int      `json:"navalKills"`
	Deaths      int      `json:"deaths"`
	Crafts      []string `json:"crafts"`
	TopWeapons  []string `json:"topWeapons"`
	PeakAltM    float64  `json:"peakAltM"`
	AvgKillRngKm float64 `json:"avgKillRngKm"`
	Playstyle   string   `json:"playstyle"`
}

type EnemyTeamAnalysis struct {
	EnemyTeam          int                  `json:"enemyTeam"`
	TopAirKillers      []EnemyPlayerProfile `json:"topAirKillers"`
	TopGroundKillers   []EnemyPlayerProfile `json:"topGroundKillers"`
	SpawnCenterXKm     float64              `json:"spawnCenterX"`
	SpawnCenterZKm     float64              `json:"spawnCenterZ"`
	AvgPeakAltM        float64              `json:"avgPeakAltM"`
	ClimbBearingDeg    float64              `json:"climbBearingDeg"`
	AvgBVRLethalKm     float64              `json:"avgBvrLethalKm"`
	MaxBVRLethalKm     float64              `json:"maxBvrLethalKm"`
	FurballHotspots    []Hotspot            `json:"furballHotspots"`
	OpeningStrategy    string               `json:"openingStrategy"`
	CounterTactics     []string             `json:"counterTactics"`
}

type DecodedMatch struct {
	DecodeVersion int               `json:"decodeVersion,omitempty"`
	Meta          ReplayMeta        `json:"meta"`
	Header       ReplayHeader      `json:"header"`
	Players      []PlayerStat      `json:"players"`
	Tracks       []FlightTrack     `json:"tracks"`
	Kills        []KillEvent       `json:"kills"`
	Damages      []DamageEvent     `json:"damages"`
	Awards       []AwardEvent      `json:"awards"`
	Chat         []ChatMessage     `json:"chat"`
	Ordnance     []OrdnanceEvent   `json:"ordnance"`
	Nukes        []NukeBurst       `json:"nukes"`
	Review      PlayerReview      `json:"review"`
	Enemy       EnemyTeamAnalysis `json:"enemy"`
	AIAnalysis  *ReplayAIAnalysis `json:"aiAnalysis,omitempty"`
	CarveErrors int               `json:"carveErrors"`
	ClientNotes []string          `json:"clientNotes"`
}

type MatchTrendPoint struct {
	ID          string         `json:"id"`
	StartLocal  string         `json:"startLocal"`
	GameType    GameModeType   `json:"gameType"`
	MapLabel    string         `json:"mapLabel"`
	Outcome     string         `json:"outcome"`
	Team        int            `json:"team"`
	Score       int            `json:"score"`
	ScorePerMin float64        `json:"spm"`
	AirKills    int            `json:"airKills"`
	GroundKills int            `json:"groundKills"`
	SAMKills    int            `json:"samKills"`
	NavalKills  int            `json:"navalKills"`
	Deaths      int            `json:"deaths"`
	MissileEvades int          `json:"evades"`
	NukeKills   int            `json:"nukeKills"`
	DeathByCat  map[string]int `json:"deathByCat"`
	Crafts      []string       `json:"crafts"`
}

type TrendsReport struct {
	MatchCount    int               `json:"matchCount"`
	WinRatePct    float64           `json:"winRatePct"`
	TotalScore    int               `json:"totalScore"`
	TotalKills    int               `json:"totalKills"`
	TotalDeaths   int               `json:"totalDeaths"`
	WeaponTotals  map[string]int    `json:"weaponTotals"`
	DeathTotals   map[string]int    `json:"deathTotals"`
	DeathAlts     []DeathAuditItem  `json:"deathAlts"`
	KillRangesKm  []float64         `json:"killRangesKm"`
	Points        []MatchTrendPoint `json:"points"`
}

// Nuclear Escalation & Map Data Models

type SubUnitOffset struct {
	DxM     float64 `json:"dxM"`
	DzM     float64 `json:"dzM"`
	Role    string  `json:"role"`              // L=Launcher, T=Tracker/FCS, S=Search, C=Cover(Pantsir/Crotale), A=Airfield/Base SPAA
	Name    string  `json:"name,omitempty"`    // Short display name e.g. HQ-11, SPYDER AIO, Pantsir-S1, Crotale NG, 2S6 Tunguska
	RangeKm float64 `json:"rangeKm,omitempty"` // Threat range in km (e.g. 30, 23, 15, 12) for priority sorting
}

type SamSite struct {
	Key            string          `json:"key"`
	ID             string          `json:"id"`
	Label          string          `json:"lbl"`
	System         string          `json:"sys"`
	Team           int             `json:"team"`
	IsLong         bool            `json:"isLong"`
	RandomRotation bool            `json:"randRot,omitempty"`
	XKm            float64         `json:"x"`
	ZKm            float64         `json:"z"`
	ElevM          float64         `json:"y"`
	Grid           string          `json:"g"`
	Keypad         int             `json:"kp"`
	CoverDesc      string          `json:"cov"`
	CoverCount     int             `json:"covN"`
	RangeKm        float64         `json:"rangeKm"`
	Subs           []SubUnitOffset `json:"subs"`
}

type BaseTarget struct {
	Key    string          `json:"key"`
	ID     string          `json:"id"`
	Label  string          `json:"lbl"`
	Kind   string          `json:"kind"` // Assembly Area | Fuel Depot | Ammo Depot | Strongpoint | TBM
	Team   int             `json:"team"`
	XKm    float64         `json:"x"`
	ZKm    float64         `json:"z"`
	ElevM  float64         `json:"y"`
	Grid   string          `json:"g"`
	Keypad int             `json:"kp"`
	AADesc string          `json:"aa"`
	Subs   []SubUnitOffset `json:"subs,omitempty"`
}

type AewRadar struct {
	Key   string  `json:"key"`
	ID    string  `json:"id"`
	Label string  `json:"lbl"`
	Class string  `json:"cls"`
	Team  int     `json:"team"`
	XKm   float64 `json:"x"`
	ZKm   float64 `json:"z"`
	ElevM float64 `json:"y"`
	Grid  string  `json:"g"`
	Keypad int    `json:"kp"`
}

type ShipUnit struct {
	Key     string       `json:"key"`
	Name    string       `json:"name"`
	Class   string       `json:"cls"`
	Role    string       `json:"role"` // Carrier | Destroyer | Frigate | Cruiser
	Team    int          `json:"team"`
	XKm     float64      `json:"x"`
	ZKm     float64      `json:"z"`
	Grid    string       `json:"g"`
	Keypad  int          `json:"kp"`
	RangeKm float64      `json:"rangeKm"`
	Route   [][2]float64 `json:"route,omitempty"` // [xKm, zKm]
}

type AirfieldSite struct {
	ID        string          `json:"id"`
	Label     string          `json:"lbl"`
	Team      int             `json:"team"`
	IsCarrier bool            `json:"car"`
	XKm       float64         `json:"x"`
	ZKm       float64         `json:"z"`
	Grid      string          `json:"g"`
	Keypad    int             `json:"kp"`
	Runway    [][2]float64    `json:"runway,omitempty"`
	AADesc    string          `json:"aa,omitempty"`
	Subs      []SubUnitOffset `json:"subs,omitempty"`
}

type ConvoyLane struct {
	Name   string       `json:"name"`
	Team   int          `json:"team"`
	Points [][2]float64 `json:"pts"`
}

type UnitSpec struct {
	UnitClass          string  `json:"unit_class"`
	DisplayName        string  `json:"display_name,omitempty"`
	UnitType           string  `json:"unit_type"`
	TargetChannels     *int    `json:"target_channels"`
	NominalRangeM      float64 `json:"nominal_range_m"`
	MaxRangeM          float64 `json:"max_range_m"`
	AIEngagementRangeM float64 `json:"ai_engagement_range_m"`
	MaxSpeedKph        float64 `json:"max_speed_kph"`
	ReloadSeconds      float64 `json:"reload_seconds"`
	AmmoCount          int     `json:"ammo_count"`
	Raw                any     `json:"raw,omitempty"`
}

type NEMapBundle struct {
	MapID       string         `json:"mapId"`
	Label       string         `json:"label"`
	Mirror      bool           `json:"mirror"`
	DataVersion string         `json:"dataVersion,omitempty"`
	MinKm       float64        `json:"minKm"`
	SpanKm      float64        `json:"spanKm"`
	WaterM      float64        `json:"waterM"`
	MaxElevM    float64        `json:"maxElevM"`
	ImageURL      string         `json:"imageUrl"`
	TopoURL       string         `json:"topoUrl"`
	RoadsURL      string         `json:"roadsUrl"`
	HeightURL     string         `json:"heightUrl,omitempty"`
	HeightMetaURL string         `json:"heightMetaUrl,omitempty"`
	SAMs          []SamSite      `json:"sams"`
	Bases       []BaseTarget   `json:"bases"`
	AEWs        []AewRadar     `json:"aews"`
	Ships       []ShipUnit     `json:"ships"`
	Airfields   []AirfieldSite `json:"airfields"`
	Convoys     []ConvoyLane   `json:"convoys"`
}

// Strategy & Pathfinder Models

type WeaponCapability struct {
	Kind       string   `json:"kind"` // glide_gps | standoff_cruise | arm | agm_tactical | lgb | ashm | nuke | dumb_bombs | rockets | aam_arh | aam_sarh | aam_ir
	Label      string   `json:"label"`
	MaxCount   int      `json:"maxCount"`
	MinRangeKm float64  `json:"minRangeKm"`
	MaxRangeKm float64  `json:"maxRangeKm"`
	OptAltM    float64  `json:"optAltM"`
	SpeedMs    float64  `json:"speedMs"`
	Examples   []string `json:"examples,omitempty"`
}

type AircraftProfile struct {
	ID             string             `json:"id"`
	Name           string             `json:"name"`
	ShortName      string             `json:"shortName"`
	Nation         string             `json:"nation"`
	BR             float64            `json:"br"`
	GroundBR       float64            `json:"groundBr,omitempty"`
	Rank           int                `json:"rank"`
	RoleClass      string             `json:"roleClass"` // fighter | strike | bomber
	MaxSpeedKmh    float64            `json:"maxSpeedKmh"`
	CruiseSpeedKmh float64            `json:"cruiseSpeedKmh"`
	HasRadar       bool               `json:"hasRadar"`
	HasRWR         bool               `json:"hasRwr"`
	HasTGP         bool               `json:"hasTgp"`
	HasCCRP        bool               `json:"hasCcrp"`
	HasCCIP        bool               `json:"hasCcip"`
	HasFlares      bool               `json:"hasFlares"`
	Weapons        []WeaponCapability `json:"weapons"`
	Tags           []string           `json:"tags,omitempty"`
}

type AircraftPlaybook struct {
	Aircraft       AircraftProfile `json:"aircraft"`
	BRBracket      string          `json:"brBracket"`
	BestNEMissions []string        `json:"bestNeMissions"`
	AirRBOpening   string          `json:"airRbOpening"`
	ClimbAltM      float64         `json:"climbAltM"`
	EngagementKm   string          `json:"engagementKm"`
	Strengths      []string        `json:"strengths"`
	Watchouts      []string        `json:"watchouts"`
	RecommendedOps []string        `json:"recommendedOps"`
}

type MissionType string

const (
	// Universal aircraft-aware missions
	MissionSead         MissionType = "sead"
	MissionSeadMulti    MissionType = "sead_multi"
	MissionEwrSnipe     MissionType = "ewr_snipe"
	MissionInterdiction MissionType = "interdiction"
	MissionCasConvoy    MissionType = "cas_convoy"
	MissionNavalStrike  MissionType = "naval_strike"
	MissionTacticalNuke MissionType = "tactical_nuke"
	MissionCapCover     MissionType = "cap_cover"

	// Legacy aliases preserved for API/MCP backward compatibility
	MissionSeadJSOW  MissionType = "sead_jsow"
	MissionSead2Site MissionType = "sead_2site"
	MissionSeadARM   MissionType = "sead_arm"
	MissionB61Nuke   MissionType = "b61_nuke"
)

type PlanRequest struct {
	MapID        string      `json:"mapId"`
	Mirror       bool        `json:"mirror"`
	MyTeam       int         `json:"myTeam"` // 1 or 2
	Mission      MissionType `json:"mission"`
	SpawnAfID    string      `json:"spawnAfId,omitempty"`
	TargetKey    string      `json:"targetKey,omitempty"`
	SecondaryKey string      `json:"secondaryKey,omitempty"`
	AircraftID   string      `json:"aircraftId,omitempty"`
	AircraftBR   float64     `json:"aircraftBr,omitempty"`
	LoadoutKind  string      `json:"loadoutKind,omitempty"`
	CruiseAltM   float64     `json:"cruiseAltM,omitempty"`
	SpeedKmh     float64     `json:"speedKmh,omitempty"`
	KilledIDs    []string    `json:"killedIds,omitempty"`
}

type RouteWaypoint struct {
	Index      int     `json:"index"`
	Name       string  `json:"name"`
	Phase      string  `json:"phase"` // takeoff | ingress | popup | launch | egress | rtb | patrol
	XKm        float64 `json:"x"`
	ZKm        float64 `json:"z"`
	AltM       float64 `json:"altM"`
	ElevM      float64 `json:"elevM"`
	Grid       string  `json:"grid"`
	HeadingDeg float64 `json:"hdgDeg"`
	LegDistKm  float64 `json:"legKm"`
	MinSamKm   float64 `json:"minSamKm"`
	Note       string  `json:"note,omitempty"`
}

type RouteAudit struct {
	ShoradCrossings int      `json:"shoradCrossings"`
	LRSamLosSteps   int      `json:"lrSamLosSteps"`
	ShipLosSteps    int      `json:"shipLosSteps"`
	MinSamClearKm   float64  `json:"minSamClearKm"`
	ClosestThreat   string   `json:"closestThreat"`
	TerrainMaskedPct float64 `json:"terrainMaskedPct"`
	Warnings        []string `json:"warnings"`
}

type RoutePlan struct {
	ID              string          `json:"id"`
	MapID           string          `json:"mapId"`
	Mirror          bool            `json:"mirror"`
	MyTeam          int             `json:"myTeam"`
	Mission         MissionType     `json:"mission"`
	Author          string          `json:"author,omitempty"`
	AircraftID      string          `json:"aircraftId,omitempty"`
	AircraftName    string          `json:"aircraftName,omitempty"`
	AircraftBR      float64         `json:"aircraftBr,omitempty"`
	AircraftNation  string          `json:"aircraftNation,omitempty"`
	LoadoutKind     string          `json:"loadoutKind,omitempty"`
	LoadoutLabel    string          `json:"loadoutLabel,omitempty"`
	WeaponExamples  []string        `json:"weaponExamples,omitempty"`
	Suitability     string          `json:"suitability,omitempty"` // optimal | viable | high_risk
	SuitabilityNote string          `json:"suitabilityNote,omitempty"`
	Title           string          `json:"title"`
	Summary         string          `json:"summary"`
	SpawnAf         AirfieldSite    `json:"spawnAf"`
	TargetLabel     string          `json:"targetLabel"`
	TargetGrid      string          `json:"targetGrid"`
	TargetXKm       float64         `json:"tx"`
	TargetZKm       float64         `json:"tz"`
	PartnerLabel    string          `json:"partnerLabel,omitempty"`
	PartnerXKm      float64         `json:"px,omitempty"`
	PartnerZKm      float64         `json:"pz,omitempty"`
	Waypoints       []RouteWaypoint `json:"waypoints"`
	LaunchXKm       float64         `json:"launchX"`
	LaunchZKm       float64         `json:"launchZ"`
	LaunchGrid      string          `json:"launchGrid"`
	LaunchBearing   float64         `json:"launchBearingDeg"`
	StandoffKm      float64         `json:"standoffKm"`
	TotalDistKm     float64         `json:"totalDistKm"`
	MissileTOFS     float64         `json:"missileTofSec"`
	RecAltM         float64         `json:"recAltM"`
	RecSpeedKmh     float64         `json:"recSpeedKmh"`
	Audit           RouteAudit      `json:"audit"`
	Steps           []string        `json:"steps"`
}

// External-AI-Authored Route Publishing (No Built-In Heuristic Generation)

type AIWaypointInput struct {
	Name  string  `json:"name"`
	Phase string  `json:"phase"` // takeoff | ingress | popup | launch | egress | rtb | patrol
	XKm   float64 `json:"x"`
	ZKm   float64 `json:"z"`
	AltM  float64 `json:"altM"`
	Note  string  `json:"note,omitempty"`
}

type AIRouteRequest struct {
	MapID           string            `json:"mapId"`
	Mirror          bool              `json:"mirror"`
	MyTeam          int               `json:"myTeam"`
	Mission         MissionType       `json:"mission,omitempty"`
	Title           string            `json:"title"`
	Summary         string            `json:"summary,omitempty"`
	AircraftID      string            `json:"aircraftId,omitempty"`
	AircraftName    string            `json:"aircraftName,omitempty"`
	LoadoutLabel    string            `json:"loadoutLabel,omitempty"`
	SpawnAfID       string            `json:"spawnAfId,omitempty"`
	TargetKey       string            `json:"targetKey,omitempty"`
	TargetLabel     string            `json:"targetLabel,omitempty"`
	TargetXKm       float64           `json:"targetXKm,omitempty"`
	TargetZKm       float64           `json:"targetZKm,omitempty"`
	PartnerLabel    string            `json:"partnerLabel,omitempty"`
	PartnerXKm      float64           `json:"partnerXKm,omitempty"`
	PartnerZKm      float64           `json:"partnerZKm,omitempty"`
	Waypoints       []AIWaypointInput `json:"waypoints"`
	WeaponSpeedMs   float64           `json:"weaponSpeedMs,omitempty"`
	RecSpeedKmh     float64           `json:"recSpeedKmh,omitempty"`
	Suitability     string            `json:"suitability,omitempty"`
	SuitabilityNote string            `json:"suitabilityNote,omitempty"`
	Checklist       []string          `json:"checklist,omitempty"`
	KilledIDs       []string          `json:"killedIds,omitempty"`
	Author          string            `json:"author,omitempty"`
}

// Pure Deterministic 16-bit Heightmap & LOS Physics Probe

type MapProbeRequest struct {
	MapID     string   `json:"mapId"`
	Mirror    bool     `json:"mirror"`
	MyTeam    int      `json:"myTeam"`
	AltM      float64  `json:"altM"`
	EndAltM   float64  `json:"endAltM,omitempty"`
	XKm       float64  `json:"x"`
	ZKm       float64  `json:"z"`
	X1Km      float64  `json:"x1,omitempty"`
	Z1Km      float64  `json:"z1,omitempty"`
	HasEnd    bool     `json:"hasEnd,omitempty"`
	KilledIDs []string `json:"killedIds,omitempty"`
}

type MapProbeResponse struct {
	ElevM            float64  `json:"elevM"`
	EndElevM         float64  `json:"endElevM,omitempty"`
	AGLM             float64  `json:"aglM"`
	Grid             string   `json:"grid"`
	Keypad           int      `json:"kp"`
	InShorad         bool     `json:"inShorad"`
	LRSamLosCount    int      `json:"lrSamLosCount"`
	ShipLosCount     int      `json:"shipLosCount"`
	NearestThreat    string   `json:"nearestThreat,omitempty"`
	NearestThreatKm  float64  `json:"nearestThreatKm,omitempty"`
	ExposedBy        []string `json:"exposedBy,omitempty"`
	DistKm           float64  `json:"distKm,omitempty"`
	BearingDeg       float64  `json:"bearingDeg,omitempty"`
	DirectLOS        *bool    `json:"directLos,omitempty"`
	PeakTerrainM     float64  `json:"peakTerrainM,omitempty"`
	PeakXKm          float64  `json:"peakXKm,omitempty"`
	PeakZKm          float64  `json:"peakZKm,omitempty"`
	ShoradCrossings  int      `json:"shoradCrossings,omitempty"`
	LRSamLosSteps    int      `json:"lrSamLosSteps,omitempty"`
	ShipLosSteps     int      `json:"shipLosSteps,omitempty"`
	TerrainMaskedPct float64  `json:"terrainMaskedPct,omitempty"`
}

type LOSGridResponse struct {
	MapID     string  `json:"mapId"`
	Mirror    bool    `json:"mirror"`
	EnemyTeam int     `json:"enemyTeam"`
	AltM      float64 `json:"altM"`
	GridSize  int     `json:"gridSize"`
	// Values per cell: 0=clear, 1=LR-SAM only, 2=SHORAD(12km), 3=DDG SM-6, 4=Multi-overlap
	Cells     []byte  `json:"cells"`
}

// Live War Thunder Port 8111 Telemetry

type LiveObj struct {
	Type       string  `json:"type"`
	Color      string  `json:"color"`
	Icon       string  `json:"icon"`
	Blink      int     `json:"blink,omitempty"`
	Category   string  `json:"cat,omitempty"`
	Side       string  `json:"side,omitempty"` // player | friendly | squad | enemy
	X          float64 `json:"x"`              // normalized 0..1 on WT map
	Y          float64 `json:"y"`              // normalized 0..1 top->bottom
	Dx         float64 `json:"dx,omitempty"`
	Dy         float64 `json:"dy,omitempty"`
	HeadingDeg float64 `json:"hdgDeg,omitempty"`
	XKm        float64 `json:"xKm,omitempty"`
	ZKm        float64 `json:"zKm,omitempty"`
	SxKm       float64 `json:"sxKm,omitempty"`
	SzKm       float64 `json:"szKm,omitempty"`
	ExKm       float64 `json:"exKm,omitempty"`
	EzKm       float64 `json:"ezKm,omitempty"`
}

type LiveBanditBRA struct {
	Icon       string  `json:"icon"`
	BearingDeg float64 `json:"bearingDeg"`
	RangeKm    float64 `json:"rangeKm"`
	HeadingDeg float64 `json:"headingDeg"`
	XKm        float64 `json:"xKm"`
	ZKm        float64 `json:"zKm"`
}

// LiveSPI describes the player's live in-game point_of_interest (SPI) crosshair
// from port 8111 along with its exact meter offset to the nearest enemy SAM pad
// or sub-unit radar (T=TRK, S=SRC, L=TEL, C=SHORAD).
type LiveSPI struct {
	XKm         float64 `json:"xKm"`
	ZKm         float64 `json:"zKm"`
	Grid        string  `json:"grid,omitempty"`
	TargetKey   string  `json:"targetKey,omitempty"`
	TargetLabel string  `json:"targetLabel,omitempty"`
	TargetKind  string  `json:"targetKind,omitempty"` // sam | aew | base | ship
	TargetXKm   float64 `json:"targetXKm,omitempty"`
	TargetZKm   float64 `json:"targetZKm,omitempty"`
	SubRole     string  `json:"subRole,omitempty"`    // T | S | L | C
	SubLabel    string  `json:"subLabel,omitempty"`   // T (TRK) | S (SRC) | L (TEL) | C (SHORAD)
	SubXKm      float64 `json:"subXKm,omitempty"`
	SubZKm      float64 `json:"subZKm,omitempty"`
	DistM       float64 `json:"distM"`
	DxM         float64 `json:"dxM"`                  // SPI - Ref (+East)
	DzM         float64 `json:"dzM"`                  // SPI - Ref (+North)
	BearingDeg     float64 `json:"bearingDeg"`           // Compass bearing from Ref to SPI
	BearingCard    string  `json:"bearingCard,omitempty"`
	Quality        string  `json:"quality"`              // dead_on | close | offset | free
	RotationLocked bool    `json:"rotationLocked,omitempty"`
}

// SamRotationLock captures the solved (or manually dialed) rigid-body yaw rotation
// for a randomly-rotated Nuclear Escalation SAM site (War Thunder 2.63.0.53+).
type SamRotationLock struct {
	SiteKey     string  `json:"siteKey"`
	SiteLabel   string  `json:"siteLabel,omitempty"`
	Locked      bool    `json:"locked"`
	Source      string  `json:"source"`               // auto_8111 | manual | unlocked
	Confidence  string  `json:"confidence,omitempty"` // high | medium | manual
	DeltaDeg    float64 `json:"deltaDeg"`             // Rigid-body XZ rotation applied to T/S/L template offsets (0..360)
	ErrorM      float64 `json:"errorM"`               // Residual fit error in meters
	MatchedObs  int     `json:"matchedObs"`           // Number of spotted unit observations matched
	LockedAtMs  int64   `json:"lockedAtMs,omitempty"`
	UpdatedAtMs int64   `json:"updatedAtMs,omitempty"`
}

// LiveHotSam aggregates confirmed live SAM activity from /hudmsg + friendly blip tracking.
type LiveHotSam struct {
	SiteKey     string  `json:"siteKey"`
	SiteLabel   string  `json:"siteLabel"`
	System      string  `json:"system"`
	XKm         float64 `json:"xKm"`
	ZKm         float64 `json:"zKm"`
	Kills       int     `json:"kills"`
	Intercepts  int     `json:"intercepts"`
	LastTimeSec int     `json:"lastTimeSec"`
	LastVictim  string  `json:"lastVictim,omitempty"`
	Confidence  string  `json:"confidence"` // high | medium | low
}

// LiveSamDeath records an attributed live SAM air kill from /hudmsg + vanished friendly blip correlation.
type LiveSamDeath struct {
	ID           int     `json:"id"`
	TimeSec      int     `json:"timeSec"`
	KillerSystem string  `json:"killerSystem"`
	Victim       string  `json:"victim"`
	Craft        string  `json:"craft,omitempty"`
	XKm          float64 `json:"xKm,omitempty"`
	ZKm          float64 `json:"zKm,omitempty"`
	HasPos       bool    `json:"hasPos"`
	SiteKey      string  `json:"siteKey,omitempty"`
	SiteLabel    string  `json:"siteLabel,omitempty"`
	DistKm       float64 `json:"distKm,omitempty"`
	Confidence   string  `json:"confidence"` // high | medium | low
	IsPlayer     bool    `json:"isPlayer,omitempty"`
	Msg          string  `json:"msg"`
}

// LiveHudEvent is a structured SAM battle-log event parsed from localhost:8111/hudmsg.
type LiveHudEvent struct {
	ID        int    `json:"id"`
	TimeSec   int    `json:"timeSec"`
	Kind      string `json:"kind"` // sam_kill_air | sam_destroyed | sam_intercept
	Component string `json:"component,omitempty"` // radar | launcher | cover
	Actor     string `json:"actor,omitempty"`
	Target    string `json:"target,omitempty"`
	System    string `json:"system,omitempty"`
	SiteKey   string `json:"siteKey,omitempty"`
	SiteLabel string `json:"siteLabel,omitempty"`
	Msg       string `json:"msg"`
}

// LiveSamStatus tracks real-time liveness and component attrition for one enemy SAM battery.
type LiveSamStatus struct {
	SiteKey         string  `json:"siteKey"`
	SiteLabel       string  `json:"siteLabel"`
	System          string  `json:"system"`
	Grid            string  `json:"grid"`
	XKm             float64 `json:"xKm"`
	ZKm             float64 `json:"zKm"`
	Status          string  `json:"status"` // hot | alive | degraded | dead | unknown
	RadarsTotal     int     `json:"radarsTotal"`
	RadarsKilled    int     `json:"radarsKilled"`
	LaunchersTotal  int     `json:"launchersTotal"`
	LaunchersKilled int     `json:"launchersKilled"`
	CoverTotal      int     `json:"coverTotal"`
	CoverKilled     int     `json:"coverKilled"`
	Kills           int     `json:"kills"`
	Intercepts      int     `json:"intercepts"`
	SpottedLive     bool    `json:"spottedLive"`
	LastActiveSec      int     `json:"lastActiveSec,omitempty"`
	LastActiveAgeSec   int     `json:"lastActiveAgeSec,omitempty"`
	CoverHot           bool    `json:"coverHot,omitempty"`
	CoverLastActiveSec int     `json:"coverLastActiveSec,omitempty"`
	StatusReason       string           `json:"statusReason,omitempty"`
	LastEvent          string           `json:"lastEvent,omitempty"`
	Confidence         string           `json:"confidence,omitempty"` // high | medium | low
	Rotation           *SamRotationLock `json:"rotation,omitempty"`
}

// LiveSamSystemSummary aggregates team-wide attrition per SAM system class (including unattributed kills).
type LiveSamSystemSummary struct {
	System                   string `json:"system"`
	SitesTotal               int    `json:"sitesTotal"`
	HotCount                 int    `json:"hotCount"`
	AliveCount               int    `json:"aliveCount"`
	DegradedCount            int    `json:"degradedCount"`
	DeadCount                int    `json:"deadCount"`
	RadarsTotal              int    `json:"radarsTotal"`
	RadarsKilled             int    `json:"radarsKilled"`
	RadarsRemaining          int    `json:"radarsRemaining"`
	UnattributedRadarsKilled int    `json:"unattributedRadarsKilled"`
	LaunchersKilled          int    `json:"launchersKilled"`
	CoverKilled              int    `json:"coverKilled"`
}

// LiveAewStatus tracks real-time liveness for one enemy AEW radar site.
type LiveAewStatus struct {
	SiteKey       string  `json:"siteKey"`
	SiteLabel     string  `json:"siteLabel"`
	Grid          string  `json:"grid"`
	XKm           float64 `json:"xKm"`
	ZKm           float64 `json:"zKm"`
	Status        string  `json:"status"` // alive | dead | unknown
	SpottedLive   bool    `json:"spottedLive"`
	LastActiveSec int     `json:"lastActiveSec,omitempty"`
	LastEvent     string  `json:"lastEvent,omitempty"`
	Confidence    string  `json:"confidence,omitempty"` // high | medium | extinct
}

type LiveState struct {
	Connected        bool                     `json:"connected"`
	InMatch          bool                     `json:"inMatch"`
	MapMinKm         float64                  `json:"mapMinKm"`
	MapMaxKm         float64                  `json:"mapMaxKm"`
	MapSpanKm        float64                  `json:"mapSpanKm"`
	DetectedID       string                   `json:"detectedMapId,omitempty"`
	DetectedMirror   bool                     `json:"detectedMirror,omitempty"`
	DetectedMyTeam   int                      `json:"detectedMyTeam,omitempty"`
	DetectedMapName  string                   `json:"detectedMapName,omitempty"`
	DetectedMode     string                   `json:"detectedMode,omitempty"` // nuclear_escalation | live_wt
	MatchSignature   string                   `json:"matchSignature,omitempty"`
	PlayerCraft      string                   `json:"playerCraft,omitempty"`
	EnemyCounts      map[string]int           `json:"enemyCounts,omitempty"`
	NearestBandit    *LiveBanditBRA           `json:"nearestBandit,omitempty"`
	SPI              *LiveSPI                 `json:"spi,omitempty"`
	HotSams          map[string]LiveHotSam      `json:"hotSams,omitempty"`
	SamStatuses      map[string]LiveSamStatus   `json:"samStatuses,omitempty"`
	SamRotations     map[string]SamRotationLock `json:"samRotations,omitempty"`
	SamSystemSummary []LiveSamSystemSummary     `json:"samSystemSummary,omitempty"`
	AewStatuses      map[string]LiveAewStatus `json:"aewStatuses,omitempty"`
	AewKillsTotal    int                      `json:"aewKillsTotal,omitempty"`
	HudClockSec      int                      `json:"hudClockSec,omitempty"`
	LiveDeaths       []LiveSamDeath           `json:"liveDeaths,omitempty"`
	HudFeed          []LiveHudEvent           `json:"hudFeed,omitempty"`
	PlayerXKm        float64                  `json:"playerXKm"`
	PlayerZKm        float64                  `json:"playerZKm"`
	AltM             float64                  `json:"altM"`
	IASKmh           float64                  `json:"iasKmh"`
	TASKmh           float64                  `json:"tasKmh"`
	Mach             float64                  `json:"mach"`
	HeadingDeg       float64                  `json:"headingDeg"`
	ClimbMs          float64                  `json:"climbMs"`
	FuelKg           float64                  `json:"fuelKg"`
	Objects          []LiveObj                `json:"objects"`
	UpdatedAt        int64                    `json:"updatedAt"`
	LogSessionID     string                   `json:"logSessionId,omitempty"`
	MatchID          int64                    `json:"matchId,omitempty"` // when this match was first seen (Unix ms); live_update messages only
	ResumedSession   bool                     `json:"resumedSession,omitempty"`
}

// LiveLogSessionMeta summarizes a persisted Port 8111 raw telemetry session on disk.
type LiveLogSessionMeta struct {
	ID             string `json:"id"`
	StartedAtMs    int64  `json:"startedAtMs"`
	UpdatedAtMs    int64  `json:"updatedAtMs"`
	EndedAtMs      int64  `json:"endedAtMs,omitempty"`
	Active         bool   `json:"active"`
	MapID          string `json:"mapId,omitempty"`
	MapName        string `json:"mapName,omitempty"`
	Mirror         bool   `json:"mirror,omitempty"`
	MyTeam         int    `json:"myTeam,omitempty"`
	Craft          string `json:"craft,omitempty"`
	HudClockSec    int    `json:"hudClockSec,omitempty"`
	TickCount      int64  `json:"tickCount"`
	HudEventCount  int64  `json:"hudEventCount"`
	LastSeq        int64  `json:"lastSeq"`
	Segments       int    `json:"segments"`
	PrunedSegments int    `json:"prunedSegments,omitempty"`
	ResumedCount   int    `json:"resumedCount,omitempty"`
	SizeBytes      int64  `json:"sizeBytes"`
}

// LiveLogStatus reports rolling quota usage, configuration, and saved 8111 sessions.
type LiveLogStatus struct {
	Enabled         bool                 `json:"enabled"`
	LogDir          string               `json:"logDir"`
	MaxMB           int                  `json:"maxMB"`
	MaxBytes        int64                `json:"maxBytes"`
	UsedBytes       int64                `json:"usedBytes"`
	UsedMB          float64              `json:"usedMB"`
	UsagePct        float64              `json:"usagePct"`
	SessionCount    int                  `json:"sessionCount"`
	ActiveSessionID string               `json:"activeSessionId,omitempty"`
	ResumedSession  bool                 `json:"resumedSession,omitempty"`
	HasCheckpoint   bool                 `json:"hasCheckpoint"`
	PrunedFiles     int64                `json:"prunedFiles"`
	PrunedBytes     int64                `json:"prunedBytes"`
	LastPrunedAtMs  int64                `json:"lastPrunedAtMs,omitempty"`
	Sessions        []LiveLogSessionMeta `json:"sessions"`
}

// Agentic Dynamic UI & Custom Layer Primitives (Controlled Live via MCP!)

type MapShape struct {
	ID          string       `json:"id"`
	Kind        string       `json:"kind"` // polyline | polygon | circle | sector | marker | heatmap
	Label       string       `json:"label,omitempty"`
	Color       string       `json:"color,omitempty"`
	FillColor   string       `json:"fillColor,omitempty"`
	LineWidth   float64      `json:"lineWidth,omitempty"`
	Dashed      bool         `json:"dashed,omitempty"`
	Arrows      bool         `json:"arrows,omitempty"`
	Points      [][2]float64 `json:"points,omitempty"`      // world [xKm, zKm]
	XKm         float64      `json:"x,omitempty"`           // single point X km
	ZKm         float64      `json:"z,omitempty"`           // single point Z km
	RadiusKm    float64      `json:"radiusKm,omitempty"`    // circle/sector/heatmap radius km
	HeadingDeg  float64      `json:"headingDeg,omitempty"`  // sector/marker heading
	SpreadDeg   float64      `json:"spreadDeg,omitempty"`   // sector angular width
	Intensity   float64      `json:"intensity,omitempty"`   // heatmap 0..1
	Icon        string       `json:"icon,omitempty"`        // star | triangle | diamond | target | alert | plane
	Tooltip     string       `json:"tooltip,omitempty"`     // markdown/text tooltip on hover
	TimestampS  *float64     `json:"timestampSec,omitempty"`
	JumpOnClick bool         `json:"jumpOnClick,omitempty"`
}

type CustomLayer struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Visible   bool       `json:"visible"`
	Opacity   float64    `json:"opacity"`
	ZIndex    int        `json:"zIndex"`
	Author    string     `json:"author"`          // e.g., "mcp-agent" | "strategy" | "arb"
	Scope     string     `json:"scope,omitempty"` // "tactical" (default) | "replay" | "both"
	UpdatedAt int64      `json:"updatedAt"`
	Shapes    []MapShape `json:"shapes"`
}

type CustomWidget struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Type      string `json:"type"`      // kpi_grid | chart | table | markdown
	Placement string `json:"placement"` // sidebar | drawer | bottom
	Order     int    `json:"order"`
	Data      any    `json:"data"`
	UpdatedAt int64  `json:"updatedAt"`
}

type TimelineAnnotation struct {
	ID    string  `json:"id"`
	TSec  float64 `json:"tSec"`
	Label string  `json:"label"`
	Color string  `json:"color,omitempty"`
	Kind  string  `json:"kind,omitempty"` // sead | nuke | bvr | danger | note
	XKm   *float64 `json:"x,omitempty"`
	ZKm   *float64 `json:"z,omitempty"`
	Note  string  `json:"note,omitempty"`
}

type MCPEvent struct {
	Timestamp int64  `json:"ts"`
	Tool      string `json:"tool"`
	Summary   string `json:"summary"`
}

type CameraState struct {
	CxKm           float64 `json:"cx"`
	CzKm           float64 `json:"cz"`
	Zoom           float64 `json:"zoom"`
	FollowPlayerID uint64  `json:"followPlayerId,omitempty"`
}

type LayerToggles struct {
	SAMs                   bool    `json:"sams"`
	Friendly               bool    `json:"friendly"`
	Bases                  bool    `json:"bases"`
	AEW                    bool    `json:"aew"`
	Ships                  bool    `json:"ships"`
	Convoys                bool    `json:"convoys"`
	SAMRings               bool    `json:"rings"`
	WTImg                  bool    `json:"wtImg"`
	Topo                   bool    `json:"topo"`
	TopoAlpha              float64 `json:"topoAlpha"`
	Roads                  bool    `json:"roads"`
	LOS                    bool    `json:"los"`
	LOSAltM                float64 `json:"losAltM"`
	Grid                   bool    `json:"grid"`
	PadSplash              bool    `json:"padSplash"`
	Route                  bool    `json:"route"`
	Live8111               bool    `json:"live8111"`
	LiveEnemyAirColor      string  `json:"liveEnemyAirColor,omitempty"`
	LiveEnemyAirShape      string  `json:"liveEnemyAirShape,omitempty"`
	LiveFriendlyAirColor   string  `json:"liveFriendlyAirColor,omitempty"`
	LiveGroundEnemyColor   string  `json:"liveGroundEnemyColor,omitempty"`
	LiveGroundShape        string  `json:"liveGroundShape,omitempty"`
	LiveShowVectors        bool    `json:"liveShowVectors"`
	LiveVectorLenPx        float64 `json:"liveVectorLenPx,omitempty"`
	LiveShowFriendlyGround bool    `json:"liveShowFriendlyGround"`
	LiveAutoSync           bool    `json:"liveAutoSync"`
	LiveFollowPlayer       bool    `json:"liveFollowPlayer"`
	LiveOwnshipRings       bool    `json:"liveOwnshipRings"`
	LiveShowAA             bool    `json:"liveShowAA"`
	LiveShowWarehouses     bool    `json:"liveShowWarehouses"`
	LiveShowStrongholds    bool    `json:"liveShowStrongholds"`
	LiveShowShips          bool    `json:"liveShowShips"`
	LiveShowArmor          bool    `json:"liveShowArmor"`
}

type ReplayControlState struct {
	ReplayID           string   `json:"replayId,omitempty"`
	Playing            bool     `json:"playing"`
	CurrentTimeSec     float64  `json:"currentTimeSec"`
	Speed              float64  `json:"speed"`
	FocusPlayerID      uint64   `json:"focusPlayerId,omitempty"`
	FilterTeam         int      `json:"filterTeam"` // 0=all, 1=T1, 2=T2
	ShowFullTrail      bool     `json:"showFullTrail"`
	ShowLabels         bool     `json:"showLabels"`
	ShowOrdnance       bool     `json:"showOrdnance"`
	ShowHotspots       bool     `json:"showHotspots"`
	HiddenPlayers      []uint64 `json:"hiddenPlayers,omitempty"`
	LabelMode          string   `json:"labelMode,omitempty"` // "smart" | "focus" | "all" | "off"
	TrailWindowSec     int      `json:"trailWindowSec"`      // 0 (off) | 60 | 90 | 180 | -1 (full sortie)
	ShowVectors        bool     `json:"showVectors"`
	ShowKills          bool     `json:"showKills"`
	ShowNukes          bool     `json:"showNukes"`
	ShowSAMs           bool     `json:"showSams"`
	ShowRings          bool     `json:"showRings"`
	ShowAirfields      bool     `json:"showAirfields"`
	ShowBases          bool     `json:"showBases"`
	ShowGrid           bool     `json:"showGrid"`
	ShowTopo           bool     `json:"showTopo"`
	TopoAlpha          float64  `json:"topoAlpha"`
	ShowRoads          bool     `json:"showRoads"`
	ShowAiLayers       bool     `json:"showAiLayers"`
	MunitionMode       string   `json:"munitionMode,omitempty"`  // "all" | "player" | "lethal_all" | "lethal_me" | "lethal_enemy" | "off"
	MunitionTypes      []string `json:"munitionTypes,omitempty"` // optional filter: ["arh","ir","sam","agm","bomb","nuke"]
	ShowBallisticArcs  bool     `json:"showBallisticArcs"`
	ShowMunitionLabels bool     `json:"showMunitionLabels"`
	ViewMode           string   `json:"viewMode,omitempty"`     // "2d" | "3d"
	Camera3DMode       string   `json:"camera3DMode,omitempty"` // "orbit" | "chase" | "iso"
	ElevScale          float64  `json:"elevScale,omitempty"`    // 1.5 | 2.5 | 4
}

type UIState struct {
	Version             int64                  `json:"version"`
	ActiveView          string                 `json:"activeView"` // tactical | replay | library | trends | live
	Theme               string                 `json:"theme"`      // dark | tacview | light
	MapID               string                 `json:"mapId"`      // city | archipelago | kamchatka | northern_islands
	Mirror              bool                   `json:"mirror"`
	MyTeam              int                    `json:"myTeam"`     // 1 or 2
	Camera              CameraState            `json:"camera"`
	Layers              LayerToggles           `json:"layers"`
	KilledIDs           []string               `json:"killedIds"`
	SelectedAfID        string                 `json:"selectedAfId,omitempty"`
	SelectedTargetKey   string                 `json:"selectedTargetKey,omitempty"`
	SelectedAircraftID  string                 `json:"selectedAircraftId,omitempty"`
	SelectedLoadout     string                 `json:"selectedLoadout,omitempty"`
	ActiveMission       MissionType            `json:"activeMission"`
	ActivePlan          *RoutePlan             `json:"activePlan,omitempty"`
	ReplayControl       ReplayControlState     `json:"replayControl"`
	CustomLayers        map[string]*CustomLayer  `json:"customLayers"`
	CustomWidgets       map[string]*CustomWidget `json:"customWidgets"`
	TimelineAnnotations []TimelineAnnotation   `json:"timelineAnnotations"`
	MCPLog              []MCPEvent             `json:"mcpLog"`
}

// WebSocket Wire Envelope
type WSMessage struct {
	Type    string `json:"type"` // state_sync | dispatch | toast | replay_indexed | live_update
	Payload any    `json:"payload"`
}
