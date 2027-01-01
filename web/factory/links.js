// The link to the projects page, where this computer has projects (/api/hello says so).
fetch('/api/hello').then((r) => r.json()).then((h) => { document.getElementById('projects-link').hidden = !h.features?.includes('projects'); }, () => {});
