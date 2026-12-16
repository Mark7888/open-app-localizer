export namespace app {
	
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

}

export namespace config {
	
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

