from pathlib import Path

def read_parts(directory):
    names = {'gate19':'upload.lua','watch19':'stream.lua','loc19':'location.inc',
             'rj19':'stalled.inc','meta19':'maps.inc','log19':'log.inc','var19':'vars.inc'}
    parts = {k:(Path(directory)/f).read_text(encoding='utf-8') for k,f in names.items()}
    for k in ['loc19','log19']:
        parts[k] = parts[k].rstrip()
    return parts
