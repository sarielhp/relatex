package engine

// HostZone keeps the host's zone for a pinned build date: relatex synctex reproduces another tool's
// LuaLaTeX, which writes even a SOURCE_DATE_EPOCH date in the zone /etc/localtime names, and its
// PDF must match byte for byte (dates included).
var HostZone bool
