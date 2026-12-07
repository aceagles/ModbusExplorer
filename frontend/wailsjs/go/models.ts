export namespace main {
	
	export class MapInfo {
	    File: string;
	    Device: string;
	    Entries: number;
	    Warnings: string[];
	
	    static createFrom(source: any = {}) {
	        return new MapInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.File = source["File"];
	        this.Device = source["Device"];
	        this.Entries = source["Entries"];
	        this.Warnings = source["Warnings"];
	    }
	}
	export class ViewState {
	    Title: string;
	    Entries: string[];
	    Rate: string;
	
	    static createFrom(source: any = {}) {
	        return new ViewState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Title = source["Title"];
	        this.Entries = source["Entries"];
	        this.Rate = source["Rate"];
	    }
	}
	export class Device {
	    Name: string;
	    Host: string;
	    Port: number;
	    Unit: number;
	    Map: string;
	    MapMissing: boolean;
	    Group: string;
	    LastUsed: string;
	    Views: ViewState[];
	
	    static createFrom(source: any = {}) {
	        return new Device(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Name = source["Name"];
	        this.Host = source["Host"];
	        this.Port = source["Port"];
	        this.Unit = source["Unit"];
	        this.Map = source["Map"];
	        this.MapMissing = source["MapMissing"];
	        this.Group = source["Group"];
	        this.LastUsed = source["LastUsed"];
	        this.Views = this.convertValues(source["Views"], ViewState);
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
	export class ConnectResult {
	    Device: Device;
	    Map?: MapInfo;
	    Warning: string;
	
	    static createFrom(source: any = {}) {
	        return new ConnectResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Device = this.convertValues(source["Device"], Device);
	        this.Map = this.convertValues(source["Map"], MapInfo);
	        this.Warning = source["Warning"];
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
	
	export class EntryInfo {
	    Name: string;
	    Address: number;
	    DocAddress: string;
	    Kind: string;
	    Type: string;
	    Unit: string;
	    Access: string;
	    Description: string;
	    Writable: boolean;
	
	    static createFrom(source: any = {}) {
	        return new EntryInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Name = source["Name"];
	        this.Address = source["Address"];
	        this.DocAddress = source["DocAddress"];
	        this.Kind = source["Kind"];
	        this.Type = source["Type"];
	        this.Unit = source["Unit"];
	        this.Access = source["Access"];
	        this.Description = source["Description"];
	        this.Writable = source["Writable"];
	    }
	}
	export class EntryValue {
	    Name: string;
	    Value: string;
	    Raw: number[];
	    Address: number;
	    Kind: string;
	    Unit: string;
	    Access: string;
	    Writable: boolean;
	    Description: string;
	    Error: string;
	
	    static createFrom(source: any = {}) {
	        return new EntryValue(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Name = source["Name"];
	        this.Value = source["Value"];
	        this.Raw = source["Raw"];
	        this.Address = source["Address"];
	        this.Kind = source["Kind"];
	        this.Unit = source["Unit"];
	        this.Access = source["Access"];
	        this.Writable = source["Writable"];
	        this.Description = source["Description"];
	        this.Error = source["Error"];
	    }
	}
	
	export class RawWriteCheck {
	    Refused: boolean;
	    Reason: string;
	    Entries: string[];
	    Unmapped: number[];
	
	    static createFrom(source: any = {}) {
	        return new RawWriteCheck(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Refused = source["Refused"];
	        this.Reason = source["Reason"];
	        this.Entries = source["Entries"];
	        this.Unmapped = source["Unmapped"];
	    }
	}
	
	export class WritePreview {
	    Entry: string;
	    Address: number;
	    Kind: string;
	    Words: number[];
	    ReadBack: string;
	
	    static createFrom(source: any = {}) {
	        return new WritePreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Entry = source["Entry"];
	        this.Address = source["Address"];
	        this.Kind = source["Kind"];
	        this.Words = source["Words"];
	        this.ReadBack = source["ReadBack"];
	    }
	}
	export class WriteState {
	    Connected: boolean;
	    WritesEnabled: boolean;
	    Host: string;
	    Port: number;
	    Unit: number;
	    Device: string;
	
	    static createFrom(source: any = {}) {
	        return new WriteState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Connected = source["Connected"];
	        this.WritesEnabled = source["WritesEnabled"];
	        this.Host = source["Host"];
	        this.Port = source["Port"];
	        this.Unit = source["Unit"];
	        this.Device = source["Device"];
	    }
	}
	export class modbusData {
	    Address: number;
	    Value: number;
	
	    static createFrom(source: any = {}) {
	        return new modbusData(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Address = source["Address"];
	        this.Value = source["Value"];
	    }
	}

}

