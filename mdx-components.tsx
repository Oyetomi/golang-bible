import { SliceWorkbench } from "@/components/course/SliceWorkbench";
import { FundamentalsWorkbench } from "@/components/course/FundamentalsWorkbench";
import { ConcurrencyWorkbench } from "@/components/course/ConcurrencyWorkbench";
import { WorkshopCard } from "@/components/course/WorkshopCard";
import { DojoCard } from "@/components/dojo/DojoCard";
import * as S from "@/components/course/server";
import * as C from "@/components/course/client";
import * as A from "@/components/course/anim";
import * as AF from "@/components/course/anim-flow";
import { HackLab } from "@/components/course/hacklab";
import { PredictLab } from "@/components/course/predictlab";
import { SpacedRecall } from "@/components/course/spacedrecall";
import { Golings } from "@/components/course/golings";
import { CodeWalk } from "@/components/course/CodeWalk";
import { AlgoTrace } from "@/components/course/AlgoTrace";
import { RangeLab } from "@/components/course/RangeLab";
import { BountyLab } from "@/components/course/BountyLab";
import { RuntimeStage } from "@/components/course/RuntimeStage";
import { CinemaAnim } from "@/components/course/CinemaAnim";
import { BankAnim } from "@/components/course/BankAnim";
import { PostRoomAnim } from "@/components/course/PostRoomAnim";
import { ELI5, MentalModel } from "@/components/course/ELI5";
import { ProjectCode } from "@/components/course/ProjectCode";
import { ProjectMap } from "@/components/course/ProjectMap";
import { Narrator } from "@/components/course/Narrator";
import { ProcAnim } from "@/components/course/ProcAnim";
import { PacketAnim } from "@/components/course/PacketAnim";
import { EnvelopeAnim, SignAnim } from "@/components/course/CryptoAnim";
import * as AD from "@/components/course/anim-domain";
import { MeasuredChart } from "@/components/course/MeasuredChart";

/* Single source of truth for the components available inside every chapter's
   MDX. Passed to compileMDX in lib/content.ts, so chapter files reference
   <HeroCard>, <ExecTimeline>, etc. directly — no import lines, no drift. */
export const mdxComponents = {
  FundamentalsWorkbench,
  SliceWorkbench,
  ConcurrencyWorkbench,
  DojoCard,
  WorkshopCard,
  // Layout / framing
  HeroCard: S.HeroCard,
  ChapterTabs: C.ChapterTabs,
  Recap: S.Recap,
  NextUp: S.NextUp,
  // Code & comparison
  BeforeAfter: S.BeforeAfter,
  GoPlayground: S.GoPlayground,
  ProjectCode,
  ProjectMap,
  Narrator,
  // Visual explainers
  ExecTimeline: C.ExecTimeline,
  Scene: C.Scene,
  // Bespoke, chapter-tailored animations (gopher-driven)
  ChannelAnim: A.ChannelAnim,
  SchedulerAnim: A.SchedulerAnim,
  GCAnim: A.GCAnim,
  SliceAnim: A.SliceAnim,
  LockAnim: A.LockAnim,
  LedgerAnim: A.LedgerAnim,
  JourneyAnim: A.JourneyAnim,
  AlgoGrid: A.AlgoGrid,
  MapAnim: A.MapAnim,
  StackHeapAnim: A.StackHeapAnim,
  GraphAnim: A.GraphAnim,
  CacheAnim: A.CacheAnim,
  CircuitAnim: A.CircuitAnim,
  PoolAnim: A.PoolAnim,
  TerminalAnim: A.TerminalAnim,
  HttpAnim: A.HttpAnim,
  SqlAnim: A.SqlAnim,
  OutboxAnim: A.OutboxAnim,
  SagaAnim: A.SagaAnim,
  RateLimitAnim: A.RateLimitAnim,
  ActorAnim: A.ActorAnim,
  LocksmithAnim: A.LocksmithAnim,
  LinkedListAnim: A.LinkedListAnim,
  TreeAnim: A.TreeAnim,
  StackQueueAnim: A.StackQueueAnim,
  SlidingWindowAnim: A.SlidingWindowAnim,
  DPTableAnim: A.DPTableAnim,
  InterfaceAnim: A.InterfaceAnim,
  IsolationAnim: A.IsolationAnim,
  CgroupAnim: A.CgroupAnim,
  OverlayAnim: A.OverlayAnim,
  GoroutineAnim: A.GoroutineAnim,
  RendezvousAnim: A.RendezvousAnim,
  RaceAnim: A.RaceAnim,
  OdometerAnim: A.OdometerAnim,
  ErrorChainAnim: A.ErrorChainAnim,
  ExpiryAnim: A.ExpiryAnim,
  RelationAnim: A.RelationAnim,
  StreamAnim: A.StreamAnim,
  LRUAnim: A.LRUAnim,
  RoundTripAnim: A.RoundTripAnim,
  ShopCacheAnim: A.ShopCacheAnim,
  LockLanesAnim: A.LockLanesAnim,
  ShutdownAnim: A.ShutdownAnim,
  PubSubAnim: A.PubSubAnim,
  DurabilityAnim: A.DurabilityAnim,
  AofTapeAnim: A.AofTapeAnim,
  FloatCentsAnim: A.FloatCentsAnim,
  OnionAnim: A.OnionAnim,
  IfaceWordsAnim: A.IfaceWordsAnim,
  TwoClocksAnim: A.TwoClocksAnim,
  ContextTreeAnim: A.ContextTreeAnim,
  // Campaign mechanism animations (security + core)
  CorsAnim: AF.CorsAnim,
  SsrfAnim: AF.SsrfAnim,
  CachePoisonAnim: AF.CachePoisonAnim,
  SmuggleAnim: AF.SmuggleAnim,
  OAuthRedirectAnim: AF.OAuthRedirectAnim,
  IdorScopeAnim: AF.IdorScopeAnim,
  ClosureAnim: AF.ClosureAnim,
  PlanAnim: A.PlanAnim,
  ReconcileAnim: A.ReconcileAnim,
  BurnAnim: A.BurnAnim,
  RolloutAnim: A.RolloutAnim,
  CodeWalk,
  AlgoTrace,
  RangeLab,
  BountyLab,
  RuntimeStage,
  CinemaAnim,
  BankAnim,
  PostRoomAnim,
  ProcAnim,
  PacketAnim,
  EnvelopeAnim, SignAnim,
  // Domain-driven and event-driven design (the Meridian disputes track)
  EventStormAnim: AD.EventStormAnim,
  ContextMapAnim: AD.ContextMapAnim,
  AggregateAnim: AD.AggregateAnim,
  PartitionAnim: AD.PartitionAnim,
  UpcastAnim: AD.UpcastAnim,
  ReadModelAnim: AD.ReadModelAnim,
  ProcessManagerAnim: AD.ProcessManagerAnim,
  KilledAnim: AD.KilledAnim,
  TraceAnim: AD.TraceAnim,
  // Measured results: bar and line charts with their numbers and source
  MeasuredChart,
  ConceptGrid: S.ConceptGrid,
  ConceptCard: S.ConceptCard,
  Gotcha: S.Gotcha,
  UnderTheHood: S.UnderTheHood,
  Callout: S.Callout,
  Define: S.Define,
  ELI5,
  MentalModel,
  // Practice
  QuickCheck: C.QuickCheck,
  Exercise: S.Exercise,
  Solution: S.Solution,
  // Challenge + progress (placeholder contract → real runner/store on the site)
  Lab: C.Lab,
  HackLab,
  PredictLab,
  SpacedRecall,
  Golings,
  Scoreboard: C.Scoreboard,
};

export type MDXComponentMap = typeof mdxComponents;
