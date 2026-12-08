export namespace engine {
	
	export class AppSettings {
	    downloadDir: string;
	    connections: number;
	    hlsWorkers: number;
	
	    static createFrom(source: any = {}) {
	        return new AppSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.downloadDir = source["downloadDir"];
	        this.connections = source["connections"];
	        this.hlsWorkers = source["hlsWorkers"];
	    }
	}
	export class DownloadRequest {
	    url: string;
	    filename: string;
	    headers: Record<string, string>;
	    engine: string;
	    audioOnly: boolean;
	    quality: string;
	    formatId: string;
	    saveDir: string;
	
	    static createFrom(source: any = {}) {
	        return new DownloadRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.url = source["url"];
	        this.filename = source["filename"];
	        this.headers = source["headers"];
	        this.engine = source["engine"];
	        this.audioOnly = source["audioOnly"];
	        this.quality = source["quality"];
	        this.formatId = source["formatId"];
	        this.saveDir = source["saveDir"];
	    }
	}
	export class DownloadTask {
	    id: string;
	    url: string;
	    filename: string;
	    filePath: string;
	    engine: string;
	    status: string;
	    progress: number;
	    downloaded: number;
	    totalSize: number;
	    speed: number;
	    eta: number;
	    message: string;
	    connections: number;
	    audioOnly: boolean;
	    quality: string;
	    formatId: string;
	    createdAt: number;
	    updatedAt: number;
	
	    static createFrom(source: any = {}) {
	        return new DownloadTask(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.url = source["url"];
	        this.filename = source["filename"];
	        this.filePath = source["filePath"];
	        this.engine = source["engine"];
	        this.status = source["status"];
	        this.progress = source["progress"];
	        this.downloaded = source["downloaded"];
	        this.totalSize = source["totalSize"];
	        this.speed = source["speed"];
	        this.eta = source["eta"];
	        this.message = source["message"];
	        this.connections = source["connections"];
	        this.audioOnly = source["audioOnly"];
	        this.quality = source["quality"];
	        this.formatId = source["formatId"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class FormatOption {
	    label: string;
	    height: number;
	    formatId: string;
	    sizeBytes: number;
	    audioOnly: boolean;
	
	    static createFrom(source: any = {}) {
	        return new FormatOption(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.height = source["height"];
	        this.formatId = source["formatId"];
	        this.sizeBytes = source["sizeBytes"];
	        this.audioOnly = source["audioOnly"];
	    }
	}
	export class MediaProbe {
	    url: string;
	    title: string;
	    thumbnail: string;
	    duration: number;
	    uploader: string;
	    formats: FormatOption[];
	
	    static createFrom(source: any = {}) {
	        return new MediaProbe(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.url = source["url"];
	        this.title = source["title"];
	        this.thumbnail = source["thumbnail"];
	        this.duration = source["duration"];
	        this.uploader = source["uploader"];
	        this.formats = this.convertValues(source["formats"], FormatOption);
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

