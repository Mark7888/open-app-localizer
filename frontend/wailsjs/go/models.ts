export namespace app {
	
	export class ApplyInfo {
	    message: string;
	    summary: resolve.Summary;
	    files: gitx.Change[];
	    author: gitx.Author;
	    authorError: string;
	    unfinished: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ApplyInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.message = source["message"];
	        this.summary = this.convertValues(source["summary"], resolve.Summary);
	        this.files = this.convertValues(source["files"], gitx.Change);
	        this.author = this.convertValues(source["author"], gitx.Author);
	        this.authorError = source["authorError"];
	        this.unfinished = source["unfinished"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class EditorOverview {
	    projectId: string;
	    languages: editor.LanguageEntry[];
	    strays: editor.Stray[];
	    problems: validate.Problem[];
	    unfinished: boolean;
	    collision: boolean;
	    namespaced: boolean;
	    ui: config.UIState;
	    resolve: resolve.State;
	
	    static createFrom(source: any = {}) {
	        return new EditorOverview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.projectId = source["projectId"];
	        this.languages = this.convertValues(source["languages"], editor.LanguageEntry);
	        this.strays = this.convertValues(source["strays"], editor.Stray);
	        this.problems = this.convertValues(source["problems"], validate.Problem);
	        this.unfinished = source["unfinished"];
	        this.collision = source["collision"];
	        this.namespaced = source["namespaced"];
	        this.ui = this.convertValues(source["ui"], config.UIState);
	        this.resolve = this.convertValues(source["resolve"], resolve.State);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ProjectInfo {
	    id: string;
	    name: string;
	    path: string;
	    layout: string;
	    primary: string;
	    primaryName: string;
	    literalDots: boolean;
	    broken: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ProjectInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.path = source["path"];
	        this.layout = source["layout"];
	        this.primary = source["primary"];
	        this.primaryName = source["primaryName"];
	        this.literalDots = source["literalDots"];
	        this.broken = source["broken"];
	    }
	}
	export class ConfigState {
	    status: string;
	    error?: string;
	    projects: ProjectInfo[];
	    problems: project.Problem[];
	
	    static createFrom(source: any = {}) {
	        return new ConfigState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.error = source["error"];
	        this.projects = this.convertValues(source["projects"], ProjectInfo);
	        this.problems = this.convertValues(source["problems"], project.Problem);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RepoState {
	    owner: string;
	    name: string;
	    clonePath: string;
	    phase: string;
	    error?: string;
	    clone: gitx.CloneProgress;
	    branch: string;
	    remote: gitx.RemoteStatus;
	    fetching: boolean;
	    lastFetch: number;
	    fetchError?: string;
	    statusError?: string;
	    config: ConfigState;
	    projectId: string;
	
	    static createFrom(source: any = {}) {
	        return new RepoState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.owner = source["owner"];
	        this.name = source["name"];
	        this.clonePath = source["clonePath"];
	        this.phase = source["phase"];
	        this.error = source["error"];
	        this.clone = this.convertValues(source["clone"], gitx.CloneProgress);
	        this.branch = source["branch"];
	        this.remote = this.convertValues(source["remote"], gitx.RemoteStatus);
	        this.fetching = source["fetching"];
	        this.lastFetch = source["lastFetch"];
	        this.fetchError = source["fetchError"];
	        this.statusError = source["statusError"];
	        this.config = this.convertValues(source["config"], ConfigState);
	        this.projectId = source["projectId"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ApplyResult {
	    state: RepoState;
	    overview: EditorOverview;
	
	    static createFrom(source: any = {}) {
	        return new ApplyResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = this.convertValues(source["state"], RepoState);
	        this.overview = this.convertValues(source["overview"], EditorOverview);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BuildInfo {
	    version: string;
	    channel: string;
	    commit: string;
	    os: string;
	    arch: string;
	    appDir: string;
	    logsDir: string;
	    license: string;
	    docsUrl: string;
	    repoUrl: string;
	
	    static createFrom(source: any = {}) {
	        return new BuildInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.channel = source["channel"];
	        this.commit = source["commit"];
	        this.os = source["os"];
	        this.arch = source["arch"];
	        this.appDir = source["appDir"];
	        this.logsDir = source["logsDir"];
	        this.license = source["license"];
	        this.docsUrl = source["docsUrl"];
	        this.repoUrl = source["repoUrl"];
	    }
	}
	
	
	export class ModeChoice {
	    ns: string;
	    path: string;
	    lang: string;
	    mode: string;
	
	    static createFrom(source: any = {}) {
	        return new ModeChoice(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ns = source["ns"];
	        this.path = source["path"];
	        this.lang = source["lang"];
	        this.mode = source["mode"];
	    }
	}
	
	export class PullResult {
	    conflict: boolean;
	    message: string;
	    state: RepoState;
	
	    static createFrom(source: any = {}) {
	        return new PullResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.conflict = source["conflict"];
	        this.message = source["message"];
	        this.state = this.convertValues(source["state"], RepoState);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PushResult {
	    rejected: boolean;
	    state: RepoState;
	
	    static createFrom(source: any = {}) {
	        return new PushResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rejected = source["rejected"];
	        this.state = this.convertValues(source["state"], RepoState);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RemovalInfo {
	    clonePath: string;
	    hasClone: boolean;
	    loss: gitx.Loss;
	
	    static createFrom(source: any = {}) {
	        return new RemovalInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.clonePath = source["clonePath"];
	        this.hasClone = source["hasClone"];
	        this.loss = this.convertValues(source["loss"], gitx.Loss);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class SettingsState {
	    settings: config.Settings;
	    problem?: string;
	
	    static createFrom(source: any = {}) {
	        return new SettingsState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.settings = this.convertValues(source["settings"], config.Settings);
	        this.problem = source["problem"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SwitchResult {
	    switched: boolean;
	    changes: gitx.Change[];
	    state: RepoState;
	
	    static createFrom(source: any = {}) {
	        return new SwitchResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.switched = source["switched"];
	        this.changes = this.convertValues(source["changes"], gitx.Change);
	        this.state = this.convertValues(source["state"], RepoState);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class UndoResult {
	    done: boolean;
	    label: string;
	    overview: EditorOverview;
	
	    static createFrom(source: any = {}) {
	        return new UndoResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.done = source["done"];
	        this.label = source["label"];
	        this.overview = this.convertValues(source["overview"], EditorOverview);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace config {
	
	export class TokenRef {
	    lang?: string;
	    ns: string;
	    path: string;
	
	    static createFrom(source: any = {}) {
	        return new TokenRef(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lang = source["lang"];
	        this.ns = source["ns"];
	        this.path = source["path"];
	    }
	}
	export class RenamePair {
	    from: TokenRef;
	    to: TokenRef;
	
	    static createFrom(source: any = {}) {
	        return new RenamePair(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.from = this.convertValues(source["from"], TokenRef);
	        this.to = this.convertValues(source["to"], TokenRef);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Repo {
	    owner: string;
	    name: string;
	    // Go type: time
	    addedAt: any;
	    lastBranch?: string;
	    lastProject?: string;
	
	    static createFrom(source: any = {}) {
	        return new Repo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.owner = source["owner"];
	        this.name = source["name"];
	        this.addedAt = this.convertValues(source["addedAt"], null);
	        this.lastBranch = source["lastBranch"];
	        this.lastProject = source["lastProject"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Settings {
	    version: number;
	    theme: string;
	    updateChannel: string;
	    nightlyCommit?: string;
	    firstRunDone: boolean;
	    singleLineCells: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.theme = source["theme"];
	        this.updateChannel = source["updateChannel"];
	        this.nightlyCommit = source["nightlyCommit"];
	        this.firstRunDone = source["firstRunDone"];
	        this.singleLineCells = source["singleLineCells"];
	    }
	}
	
	export class UIState {
	    language: string;
	    collapsed: string[];
	    filters: string[];
	    problemsOpen: boolean;
	
	    static createFrom(source: any = {}) {
	        return new UIState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.language = source["language"];
	        this.collapsed = source["collapsed"];
	        this.filters = source["filters"];
	        this.problemsOpen = source["problemsOpen"];
	    }
	}

}

export namespace editor {
	
	export class Cell {
	    kind: string;
	    value: string;
	    state: string;
	    present: boolean;
	    previous?: string;
	
	    static createFrom(source: any = {}) {
	        return new Cell(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.value = source["value"];
	        this.state = source["state"];
	        this.present = source["present"];
	        this.previous = source["previous"];
	    }
	}
	export class FileInfo {
	    ns: string;
	    rel: string;
	    readOnly: boolean;
	    error: string;
	    exists: boolean;
	
	    static createFrom(source: any = {}) {
	        return new FileInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ns = source["ns"];
	        this.rel = source["rel"];
	        this.readOnly = source["readOnly"];
	        this.error = source["error"];
	        this.exists = source["exists"];
	    }
	}
	export class LanguageEntry {
	    code: string;
	    name: string;
	    file: string;
	    primary: boolean;
	    counts: snapshot.Counts;
	    errors: number;
	    warnings: number;
	
	    static createFrom(source: any = {}) {
	        return new LanguageEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.name = source["name"];
	        this.file = source["file"];
	        this.primary = source["primary"];
	        this.counts = this.convertValues(source["counts"], snapshot.Counts);
	        this.errors = source["errors"];
	        this.warnings = source["warnings"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RowProblem {
	    id: string;
	    level: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new RowProblem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.level = source["level"];
	        this.message = source["message"];
	    }
	}
	export class Row {
	    id: string;
	    parent: string;
	    depth: number;
	    kind: string;
	    ns: string;
	    path: string;
	    key: string;
	    dotted: string;
	    plural: string;
	    left?: Cell;
	    right?: Cell;
	    leftProblems: RowProblem[];
	    rightProblems: RowProblem[];
	
	    static createFrom(source: any = {}) {
	        return new Row(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.parent = source["parent"];
	        this.depth = source["depth"];
	        this.kind = source["kind"];
	        this.ns = source["ns"];
	        this.path = source["path"];
	        this.key = source["key"];
	        this.dotted = source["dotted"];
	        this.plural = source["plural"];
	        this.left = this.convertValues(source["left"], Cell);
	        this.right = this.convertValues(source["right"], Cell);
	        this.leftProblems = this.convertValues(source["leftProblems"], RowProblem);
	        this.rightProblems = this.convertValues(source["rightProblems"], RowProblem);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class Stray {
	    file: string;
	    unknownLanguage: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Stray(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.file = source["file"];
	        this.unknownLanguage = source["unknownLanguage"];
	    }
	}
	export class View {
	    lang: string;
	    primary: string;
	    rows: Row[];
	    leftFiles: FileInfo[];
	    rightFiles: FileInfo[];
	
	    static createFrom(source: any = {}) {
	        return new View(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lang = source["lang"];
	        this.primary = source["primary"];
	        this.rows = this.convertValues(source["rows"], Row);
	        this.leftFiles = this.convertValues(source["leftFiles"], FileInfo);
	        this.rightFiles = this.convertValues(source["rightFiles"], FileInfo);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace github {
	
	export class Repo {
	    owner: string;
	    name: string;
	    fullName: string;
	    description: string;
	    private: boolean;
	    defaultBranch: string;
	    pushedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Repo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.owner = source["owner"];
	        this.name = source["name"];
	        this.fullName = source["fullName"];
	        this.description = source["description"];
	        this.private = source["private"];
	        this.defaultBranch = source["defaultBranch"];
	        this.pushedAt = source["pushedAt"];
	    }
	}
	export class OrgRepos {
	    org: string;
	    repos: Repo[];
	
	    static createFrom(source: any = {}) {
	        return new OrgRepos(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.org = source["org"];
	        this.repos = this.convertValues(source["repos"], Repo);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class RepoList {
	    login: string;
	    own: Repo[];
	    collaborator: Repo[];
	    organizations: OrgRepos[];
	
	    static createFrom(source: any = {}) {
	        return new RepoList(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.login = source["login"];
	        this.own = this.convertValues(source["own"], Repo);
	        this.collaborator = this.convertValues(source["collaborator"], Repo);
	        this.organizations = this.convertValues(source["organizations"], OrgRepos);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace gitx {
	
	export class Author {
	    name: string;
	    email: string;
	
	    static createFrom(source: any = {}) {
	        return new Author(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.email = source["email"];
	    }
	}
	export class Branch {
	    name: string;
	    local: boolean;
	    remote: boolean;
	    current: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Branch(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.local = source["local"];
	        this.remote = source["remote"];
	        this.current = source["current"];
	    }
	}
	export class Change {
	    path: string;
	    origPath?: string;
	    kind: string;
	
	    static createFrom(source: any = {}) {
	        return new Change(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.origPath = source["origPath"];
	        this.kind = source["kind"];
	    }
	}
	export class CloneProgress {
	    phase: string;
	    percent: number;
	
	    static createFrom(source: any = {}) {
	        return new CloneProgress(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.phase = source["phase"];
	        this.percent = source["percent"];
	    }
	}
	export class Commit {
	    hash: string;
	    subject: string;
	    author: string;
	    // Go type: time
	    time: any;
	    files: string[];
	
	    static createFrom(source: any = {}) {
	        return new Commit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hash = source["hash"];
	        this.subject = source["subject"];
	        this.author = source["author"];
	        this.time = this.convertValues(source["time"], null);
	        this.files = source["files"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Loss {
	    commits: Commit[];
	    changes: Change[];
	
	    static createFrom(source: any = {}) {
	        return new Loss(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.commits = this.convertValues(source["commits"], Commit);
	        this.changes = this.convertValues(source["changes"], Change);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RemoteStatus {
	    branch: string;
	    upstream: string;
	    hasUpstream: boolean;
	    ahead: number;
	    behind: number;
	
	    static createFrom(source: any = {}) {
	        return new RemoteStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.branch = source["branch"];
	        this.upstream = source["upstream"];
	        this.hasUpstream = source["hasUpstream"];
	        this.ahead = source["ahead"];
	        this.behind = source["behind"];
	    }
	}

}

export namespace i18n {
	
	export class KnownLanguage {
	    code: string;
	    name: string;
	
	    static createFrom(source: any = {}) {
	        return new KnownLanguage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.name = source["name"];
	    }
	}

}

export namespace project {
	
	export class Dir {
	    name: string;
	    path: string;
	    hasChildren: boolean;
	    suggested: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Dir(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.hasChildren = source["hasChildren"];
	        this.suggested = source["suggested"];
	    }
	}
	export class Language {
	    code: string;
	    name: string;
	
	    static createFrom(source: any = {}) {
	        return new Language(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.name = source["name"];
	    }
	}
	export class Folder {
	    path: string;
	    layout: string;
	    languages: Language[];
	    unknown: string[];
	    problem?: string;
	    suggestedName: string;
	    suggestedPrimary: string;
	
	    static createFrom(source: any = {}) {
	        return new Folder(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.layout = source["layout"];
	        this.languages = this.convertValues(source["languages"], Language);
	        this.unknown = source["unknown"];
	        this.problem = source["problem"];
	        this.suggestedName = source["suggestedName"];
	        this.suggestedPrimary = source["suggestedPrimary"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Input {
	    name: string;
	    path: string;
	    layout: string;
	    primary: string;
	    literalDots: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Input(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.layout = source["layout"];
	        this.primary = source["primary"];
	        this.literalDots = source["literalDots"];
	    }
	}
	
	export class Problem {
	    projectId: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new Problem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.projectId = source["projectId"];
	        this.message = source["message"];
	    }
	}

}

export namespace resolve {
	
	export class Candidate {
	    ns: string;
	    path: string;
	    key: string;
	    value: string;
	    exact: boolean;
	    similarity: number;
	    moved: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Candidate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ns = source["ns"];
	        this.path = source["path"];
	        this.key = source["key"];
	        this.value = source["value"];
	        this.exact = source["exact"];
	        this.similarity = source["similarity"];
	        this.moved = source["moved"];
	    }
	}
	export class LanguageChanges {
	    lang: string;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new LanguageChanges(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lang = source["lang"];
	        this.count = source["count"];
	    }
	}
	export class Rename {
	    ns: string;
	    path: string;
	    key: string;
	    value: string;
	    candidates: Candidate[];
	    suggested: number;
	
	    static createFrom(source: any = {}) {
	        return new Rename(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ns = source["ns"];
	        this.path = source["path"];
	        this.key = source["key"];
	        this.value = source["value"];
	        this.candidates = this.convertValues(source["candidates"], Candidate);
	        this.suggested = source["suggested"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Token {
	    ns: string;
	    path: string;
	    key: string;
	    value: string;
	    state: string;
	    previous?: string;
	
	    static createFrom(source: any = {}) {
	        return new Token(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ns = source["ns"];
	        this.path = source["path"];
	        this.key = source["key"];
	        this.value = source["value"];
	        this.state = source["state"];
	        this.previous = source["previous"];
	    }
	}
	export class StepInfo {
	    step: number;
	    status: string;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new StepInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.step = source["step"];
	        this.status = source["status"];
	        this.count = source["count"];
	    }
	}
	export class State {
	    current: number;
	    steps: StepInfo[];
	    changes: LanguageChanges[];
	    renames: Rename[];
	    deletions: Token[];
	    translations: Token[];
	    missing: number;
	    absent: number;
	    toApprove: number;
	    problems: number;
	    canApply: boolean;
	
	    static createFrom(source: any = {}) {
	        return new State(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.current = source["current"];
	        this.steps = this.convertValues(source["steps"], StepInfo);
	        this.changes = this.convertValues(source["changes"], LanguageChanges);
	        this.renames = this.convertValues(source["renames"], Rename);
	        this.deletions = this.convertValues(source["deletions"], Token);
	        this.translations = this.convertValues(source["translations"], Token);
	        this.missing = source["missing"];
	        this.absent = source["absent"];
	        this.toApprove = source["toApprove"];
	        this.problems = source["problems"];
	        this.canApply = source["canApply"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class Summary {
	    added: number;
	    changed: number;
	    renamed: number;
	    deleted: number;
	    languages: string[];
	
	    static createFrom(source: any = {}) {
	        return new Summary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.added = source["added"];
	        this.changed = source["changed"];
	        this.renamed = source["renamed"];
	        this.deleted = source["deleted"];
	        this.languages = source["languages"];
	    }
	}

}

export namespace snapshot {
	
	export class Counts {
	    added: number;
	    changed: number;
	    deleted: number;
	    missing: number;
	
	    static createFrom(source: any = {}) {
	        return new Counts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.added = source["added"];
	        this.changed = source["changed"];
	        this.deleted = source["deleted"];
	        this.missing = source["missing"];
	    }
	}

}

export namespace tools {
	
	export class Dep {
	    id: string;
	    status: string;
	    version?: string;
	    minimum?: string;
	    detail?: string;
	
	    static createFrom(source: any = {}) {
	        return new Dep(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.status = source["status"];
	        this.version = source["version"];
	        this.minimum = source["minimum"];
	        this.detail = source["detail"];
	    }
	}
	export class DepReport {
	    items: Dep[];
	    ok: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DepReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], Dep);
	        this.ok = source["ok"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace update {
	
	export class BuildOrigin {
	    repository: string;
	    branch: string;
	    fork: boolean;
	    pullRequest?: number;
	    pullRequestTitle?: string;
	    changesWorkflows: boolean;
	    commitMessage: string;
	    author: string;
	    url: string;
	    runUrl: string;
	
	    static createFrom(source: any = {}) {
	        return new BuildOrigin(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.repository = source["repository"];
	        this.branch = source["branch"];
	        this.fork = source["fork"];
	        this.pullRequest = source["pullRequest"];
	        this.pullRequestTitle = source["pullRequestTitle"];
	        this.changesWorkflows = source["changesWorkflows"];
	        this.commitMessage = source["commitMessage"];
	        this.author = source["author"];
	        this.url = source["url"];
	        this.runUrl = source["runUrl"];
	    }
	}
	export class BuildView {
	    version: string;
	    channel: string;
	    commit: string;
	    stamp: number;
	
	    static createFrom(source: any = {}) {
	        return new BuildView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.channel = source["channel"];
	        this.commit = source["commit"];
	        this.stamp = source["stamp"];
	    }
	}
	export class Candidate {
	    version: string;
	    channel: string;
	    commit: string;
	    stamp: number;
	    older: boolean;
	    signed: boolean;
	    needsConfirmation: boolean;
	    building: boolean;
	    origin?: BuildOrigin;
	
	    static createFrom(source: any = {}) {
	        return new Candidate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.channel = source["channel"];
	        this.commit = source["commit"];
	        this.stamp = source["stamp"];
	        this.older = source["older"];
	        this.signed = source["signed"];
	        this.needsConfirmation = source["needsConfirmation"];
	        this.building = source["building"];
	        this.origin = this.convertValues(source["origin"], BuildOrigin);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DownloadProgress {
	    done: number;
	    total: number;
	
	    static createFrom(source: any = {}) {
	        return new DownloadProgress(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.done = source["done"];
	        this.total = source["total"];
	    }
	}
	export class InstallRequest {
	    confirm: boolean;
	    allowOlder: boolean;
	
	    static createFrom(source: any = {}) {
	        return new InstallRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.confirm = source["confirm"];
	        this.allowOlder = source["allowOlder"];
	    }
	}
	export class View {
	    current: BuildView;
	    channel: string;
	    nightlyCommit: string;
	    state: string;
	    message: string;
	    failedRun?: string;
	    available?: Candidate;
	    progress?: DownloadProgress;
	    // Go type: time
	    lastChecked?: any;
	    canInstall: boolean;
	    cannotInstall?: string;
	    downloadPage: string;
	
	    static createFrom(source: any = {}) {
	        return new View(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.current = this.convertValues(source["current"], BuildView);
	        this.channel = source["channel"];
	        this.nightlyCommit = source["nightlyCommit"];
	        this.state = source["state"];
	        this.message = source["message"];
	        this.failedRun = source["failedRun"];
	        this.available = this.convertValues(source["available"], Candidate);
	        this.progress = this.convertValues(source["progress"], DownloadProgress);
	        this.lastChecked = this.convertValues(source["lastChecked"], null);
	        this.canInstall = source["canInstall"];
	        this.cannotInstall = source["cannotInstall"];
	        this.downloadPage = source["downloadPage"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace validate {
	
	export class Problem {
	    id: string;
	    kind: string;
	    level: string;
	    blocks: boolean;
	    lang: string;
	    ns: string;
	    file: string;
	    token: string;
	    key: string;
	    line: number;
	    column: number;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new Problem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.level = source["level"];
	        this.blocks = source["blocks"];
	        this.lang = source["lang"];
	        this.ns = source["ns"];
	        this.file = source["file"];
	        this.token = source["token"];
	        this.key = source["key"];
	        this.line = source["line"];
	        this.column = source["column"];
	        this.message = source["message"];
	    }
	}

}

