#!/usr/bin/env python3
"""Runs the host build of q2-emuhub as Q2 Pod would (fake /dev/fb0 from fbshim.so, input as
datagrams on /tmp/q2-emuhub.input.sock, TERM to end it), against a GitHub made of files (AT_API:
a file:// folder), with test/fakegame standing in for PSX Emu's binary.

It checks: a .psxemu at the card's root (the player's games only) moves into .emuhub/emus; Centre
on a console with no emulator installed opens Downloads at it, which asks GitHub; GET installs the
release; the sheet's Play starts it from its folder with Q2 Pod's sound arguments and every datagram
is passed on; Centre on the console starts it straight away; Uninstall keeps the player's games;
a console with no emulator says so; every frame shown matches the whole frame. Frames land in
OUT_DIR/*.raw (view.py makes them PNGs).

Usage: drive.py BUILD_DIR OUT_DIR"""
import json, os, shutil, socket, subprocess, sys, tempfile, time, zipfile

build, outdir = map(os.path.abspath, sys.argv[1:3])
repo = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SOCK = '/tmp/q2-emuhub.input.sock'
tmp = tempfile.mkdtemp()
card, gh = os.path.join(tmp, 'card'), os.path.join(tmp, 'github')
app = os.path.join(card, '.emuhub')
os.makedirs(app)
shutil.copy(os.path.join(build, 'q2-emuhub'), app)
shutil.copy(os.path.join(repo, 'card', '.emuhub', 'q2app'), app)
shutil.copytree(os.path.join(repo, 'card', '.emuhub', 'assets'), os.path.join(app, 'assets'))
subprocess.run([sys.executable, os.path.join(repo, 'tools', 'arduboy-model.py'), os.path.join(app, 'assets', '10-arduboy.q2m')], check=True)
# an older copy's leftovers in the folder itself: the Game Boy Color's model, and a look that assets/ has
open(os.path.join(app, '03-gameboycolor.q2m'), 'wb').write(b'old')
shutil.copy(os.path.join(app, 'assets', 'look.q2l'), app)
shutil.copy(os.path.join(repo, 'catalog.txt'), app)
# Q2_TEST_LANG=vi: Q2 Pod set to that language, its config and its copy of the table as on the Q2
shutil.copytree(os.path.join(repo, 'lang'), os.path.join(app, 'lang'))
lang = os.environ.get('Q2_TEST_LANG', '')
q2_data = os.path.join(tmp, 'data')
os.makedirs(q2_data)
open(os.path.join(q2_data, 'config.ini'), 'w').write(f'[Q2POD]\nLANG={lang}\n')
if lang:
    open(os.path.join(q2_data, f'q2-lang-{lang}.tsv'), 'w').write('#\n')
os.environ['Q2_LANG_DATA'] = q2_data
fake = open(os.path.join(build, 'fakegame'), 'rb').read() + b'\0/mnt/mmc/.psxemu\0'  # its fallback folder, as PSX Emu has

def release(owner_repo, tag, zipname, members):
    d = os.path.join(gh, 'api', 'repos', owner_repo)
    os.makedirs(d, exist_ok=True)
    zp = os.path.join(gh, 'dl', owner_repo, tag, zipname)
    os.makedirs(os.path.dirname(zp), exist_ok=True)
    with zipfile.ZipFile(zp, 'w', zipfile.ZIP_DEFLATED) as z:
        for name, data in members.items():
            z.writestr(name, data)
    rel = [{'tag_name': tag, 'name': tag, 'published_at': '2026-11-30T10:00:00Z', 'body': 'Faster.', 'draft': False,
            'prerelease': False, 'assets': [{'name': zipname, 'size': os.path.getsize(zp), 'browser_download_url': 'file://' + zp}]}]
    json.dump(rel, open(os.path.join(d, 'releases'), 'w'))

release('Carbon-66/Q2-PSXEmu', 'v0.3', 'q2-psxemu-card.zip',
        {'.psxemu/q2-psxemu': fake, '.psxemu/q2app': b'name=PSX Emu\ngame=1\naudio=1\nneeds=devices\n',
         '.psxemu/README.txt': b'psx\n', '.psxemu/games/': b''})

release('lampsonlnguyen/q2-n64', 'v0.9.0', 'n64.zip',
        {'.n64/q2-n64': open(os.path.join(build, 'fakegame'), 'rb').read() + b'\0/mnt/mmc/q2-n64\0/mnt/mmc/ROMs/n64\0/mnt/mmc/\0/mnt/mmc/.n64\0/mnt/mmcard\0', '.n64/q2app': b'name=N64\ngame=1\naudio=1\nrow=games\nneeds=devices\n',
         '.n64/roms.ini': b'db\n'})

release('lampsonlnguyen/q2-boy', 'v0.4.4', 'q2-boy_v0.4.4.zip',
        {'Copy-to-SD/.boy/q2-boy': open(os.path.join(build, 'fakegame'), 'rb').read() + b'\0/mnt/mmc/q2-boy\0/mnt/mmc\0/mnt/mmc/ROMs\0',
         'Copy-to-SD/.boy/q2app': b'name=Pocket Boy\ngame=1\naudio=2\ngameview=1\nrow=games\nroot=1\nneeds=devices\n',
         'Source/package/Copy-to-SD/.boy/q2app': b'name=Pocket Boy\n'})

for no_release in ('lampsonlnguyen/q2-pico8', 'lampsonlnguyen/q2-atari2600'):  # asked, with none yet: GitHub's
    os.makedirs(os.path.join(gh, 'api', 'repos', no_release), exist_ok=True)       # check goes on to PokeMini
    json.dump([], open(os.path.join(gh, 'api', 'repos', no_release, 'releases'), 'w'))
release('lampsonlnguyen/q2-pokemini', 'v0.1.0-beta.1', 'q2-pokemini.zip',
        {'.pokemini/q2-pokemini': open(os.path.join(build, 'fakegame'), 'rb').read() + b'\0/mnt/mmc/.emuhub/q2-pokemini\0/mnt/mmc/.emuhub\0v0.1.0-beta.1\0',
         '.pokemini/q2app': b'name=PokeMini\ngame=1\naudio=2\ngameview=1\nrow=games\nroot=1\nneeds=devices\n'})
release('lampsonlnguyen/q2-arduboy', 'v0.1.0-alpha1', 'q2-arduboy.zip',
        {'.arduboy/q2-arduboy': b'OLD BROKEN BUILD',
         '.arduboy/q2app': b'name=Arduboy\ngame=1\naudio=1\nrow=games\n'})
ardu_api = os.path.join(gh, 'api', 'repos', 'lampsonlnguyen/q2-arduboy', 'releases')
with open(ardu_api) as f:
    old_ardu = json.load(f)[0]
release('lampsonlnguyen/q2-arduboy', 'v0.1.0-alpha2', 'q2-arduboy.zip',
        {'.arduboy/q2-arduboy': open(os.path.join(build, 'fakegame'), 'rb').read(),
         '.arduboy/q2app': b'name=Arduboy\ngame=1\naudio=1\nrow=games\n',
         '.arduboy/licenses/Ardens-MIT.txt': b'license'})
with open(ardu_api) as f:
    new_ardu = json.load(f)[0]
new_ardu['published_at'] = '2026-12-09T21:47:12Z'
new_ardu['prerelease'] = True
# Reproduce the real GitHub response: old stable release first.
with open(ardu_api, 'w') as f:
    json.dump([old_ardu, new_ardu], f)
for rel_path, body in (('q2-arduboy/ROMs/Test.hex', 'game'), ('q2-arduboy/Saves/Test.sav', 'save')):
    path = os.path.join(card, rel_path)
    os.makedirs(os.path.dirname(path), exist_ok=True)
    open(path, 'w').write(body)
# Neo Geo Pocket: its card zip as q2-neogeopocket's CI makes it (the player, q2app, the insert scene);
# its program names its files inside .emuhub. A Neo Geo Pocket ROM already at the card's root
# ROMs/ngp moves into the shared library.
release('lampsonlnguyen/q2-neogeopocket', 'v0.2.0-beta.1', 'q2-neogeopocket.zip',
        {'.neogeopocket/q2-neogeopocket': open(os.path.join(build, 'fakegame'), 'rb').read() +
         b'\0/mnt/mmc/.emuhub/q2-neogeopocket\0/mnt/mmc/.emuhub\0',
         '.neogeopocket/q2app': b'name=Neo Geo Pocket\ngame=1\naudio=2\ngameview=1\nrow=games\nroot=1\nneeds=devices\n',
         '.neogeopocket/slot-ngp.q2s': b'scene',
         '.neogeopocket/licenses/RACE-license.txt': b'license'})
# iPod Games: its card zip as q2-ipg-emu's CI makes it, beside a loose game the installer must pass over.
release('lampsonlnguyen/q2-ipg-emu', 'v0.3.0-beta.1', 'q2-ipg-emu.zip',
        {'.ipg-emu/q2-ipg-emu': open(os.path.join(build, 'fakegame'), 'rb').read(),
         '.ipg-emu/q2app': b'name=iPod Games\ngame=1\ngameview=1\naudio=2\nwifi=0\nrelocatable=1\n',
         '.ipg-emu/LICENSE': b'license'})
ipod_api = os.path.join(gh, 'api', 'repos', 'lampsonlnguyen/q2-ipg-emu', 'releases')
ipod_rel = json.load(open(ipod_api))
ipod_rel[0]['prerelease'] = True
ipod_rel[0]['assets'].insert(0, {'name': 'Demo.ipg', 'size': 9, 'browser_download_url': 'file:///nowhere/Demo.ipg'})
json.dump(ipod_rel, open(ipod_api, 'w'))
os.makedirs(os.path.join(app, 'ROMs', 'ipod'))
open(os.path.join(app, 'ROMs', 'ipod', 'Bricks.ipg'), 'w').write('game')
os.makedirs(os.path.join(card, 'ROMs', 'ngp'), exist_ok=True)
open(os.path.join(card, 'ROMs', 'ngp', 'Sunset Run.ngc'), 'w').write('rom')
# Playdate's published standalone package still has root-relative ROM/data and helper paths.
release('lampsonlnguyen/q2-playdate', 'v0.1.0', 'q2-playdate-card.zip',
        {'.playdate/q2-playdate': open(os.path.join(build, 'fakegame'), 'rb').read() +
         b'\0/mnt/mmc/ROMs/playdate\0/mnt/mmc/q2-playdate/saves\0/mnt/mmc/.playdate/q2-playdate-itch\0/mnt/mmc/.emuhub/ROMs/playdate\0',
         '.playdate/q2app': b'name=Playdate\ngame=1\naudio=2\ngameview=1\nrow=games\nneeds=devices\n',
         '.playdate/q2-playdate-itch': b'helper'})
for rel_path, body in (('ROMs/playdate/Test.pdx/pdxinfo', 'game'), ('q2-playdate/saves/Test/data', 'save')):
    path = os.path.join(card, rel_path)
    os.makedirs(os.path.dirname(path), exist_ok=True)
    open(path, 'w').write(body)
# an older PokeMini at the root, copied there by hand, with the player's ROM, save and BIOS already in .emuhub
os.makedirs(os.path.join(card, '.pokemini'))
open(os.path.join(card, '.pokemini', 'q2-pokemini'), 'wb').write(open(os.path.join(build, 'fakegame'), 'rb').read() + b'\0old\0')
open(os.path.join(card, '.pokemini', 'q2app'), 'wb').write(b'name=PokeMini\ngame=1\naudio=2\ngameview=1\nrow=games\nroot=1\nneeds=devices\n')
for rel_path, text in (('ROMs/pokemini/Pinball.min', 'rom'), ('q2-pokemini/Saves/pokemini/Pinball.eep', 'eeprom'), ('q2-pokemini/bios.min', 'bios')):
    os.makedirs(os.path.dirname(os.path.join(app, rel_path)), exist_ok=True)
    open(os.path.join(app, rel_path), 'w').write(text)

# a .psxemu at the root with only the player's games and BIOS (an old install's leftovers)
root_psx = os.path.join(card, '.psxemu')
os.makedirs(os.path.join(root_psx, 'games'))
os.makedirs(os.path.join(root_psx, 'bios'))
open(os.path.join(root_psx, 'games', 'Crash.cue'), 'w').write('the player\'s own')
open(os.path.join(root_psx, 'bios', 'scph1001.bin'), 'w').write('bios')
psx = os.path.join(app, 'emus', 'psxemu')
# ASCII Turn, this launcher's earlier name, left an emulator in .asciiturn/emus and its record
old = os.path.join(card, '.asciiturn')
os.makedirs(os.path.join(old, 'emus', 'pico8'))
open(os.path.join(old, 'emus', 'pico8', 'cart.p8'), 'w').write('cart')
open(os.path.join(old, 'asciiturn.sav'), 'w').write('# old\n')
# N64's data folder at the root, as an N64 run from .n64 makes it, with a ROM and a save
os.makedirs(os.path.join(card, 'q2-n64', 'ROMs'))
os.makedirs(os.path.join(card, 'q2-n64', 'SaveGames'))
open(os.path.join(card, 'q2-n64', 'ROMs', 'Mario.z64'), 'w').write('rom')
open(os.path.join(card, 'q2-n64', 'SaveGames', 'Mario.eep'), 'w').write('save')
# the shared layout at the root, as v2.1 made it, and an Atari 2600 installed there
for rel, body in (('ROMs/gb/Tetris.gb', 'rom'), ('atari2600/ROMs/Pitfall.a26', 'rom'), ('atari2600/Covers/Pitfall.jpg', 'jpg'),
                  ('q2-boy/Saves/gb/Tetris.sav', 'save'), ('q2-pico8/covers/celeste.png', 'png')):
    os.makedirs(os.path.dirname(os.path.join(card, rel)), exist_ok=True)
    open(os.path.join(card, rel), 'w').write(body)
os.makedirs(os.path.join(card, '.atari2600'))
open(os.path.join(card, '.atari2600', 'q2-atari2600'), 'wb').write(b'x\0/mnt/mmc/.atari2600/ROMs\0')
open(os.path.join(card, '.atari2600', 'q2app'), 'w').write('name=Atari 2600\ngame=1\naudio=1\n')

dump = os.path.join(tmp, 'fb.raw')
env = dict(os.environ, LD_PRELOAD=os.path.join(build, 'fbshim.so'), FB_DUMP=dump, FB_FINAL=os.path.join(tmp, 'fb.final'),
           AT_API='file://' + os.path.join(gh, 'api'), TZ='UTC', AT_TEST_DELAY_MS='1200',
           FB_MEM=os.path.join(tmp, 'fb.mem'), FAKE_DRAW='1')
if os.path.exists(SOCK):
    os.unlink(SOCK)
# Q2 Pod's side of the sound: Emu Hub (audio=2) and the emulators ask in /tmp/q2-emuhub.audio
import threading
CAPS = '/tmp/q2-addon.caps'
had_caps = open(CAPS).read() if os.path.exists(CAPS) else None
open(CAPS, 'w').write('game audio2 gameview dim volume\n')
HUB_AUDIO = '/tmp/q2-emuhub.audio'
sound_log, fw_stop = [], threading.Event()
def firmware():
    while not fw_stop.is_set():
        try:
            a = open(HUB_AUDIO).read().strip()
        except OSError:
            a = None
        if a == 'game':
            open(HUB_AUDIO + '.t', 'w').write('plughw:0,0 80\n'); os.rename(HUB_AUDIO + '.t', HUB_AUDIO)
            sound_log.append('take')
        elif a == 'music':
            os.unlink(HUB_AUDIO); sound_log.append('back')
        time.sleep(0.03)
threading.Thread(target=firmware, daemon=True).start()
proc = subprocess.Popen([os.path.join(app, 'q2-emuhub')], env=env, cwd=tmp)
log = os.path.join(app, 'emuhub.log')
fails = []

def logtext():
    return open(log).read() if os.path.exists(log) else ''

def wait_for(cond, secs, what):
    end = time.time() + secs
    while time.time() < end:
        if cond():
            return True
        time.sleep(0.05)
    fails.append(f'no {what} after {secs} s')
    return False

def check(ok, what):
    print(('ok: ' if ok else 'FAIL: ') + what)
    if not ok:
        fails.append(what)

wait_for(lambda: os.path.exists(SOCK), 5, 'input socket')
s = socket.socket(socket.AF_UNIX, socket.SOCK_DGRAM)

def send(m):
    s.sendto(m.encode(), SOCK)
    time.sleep(0.03)

def key(code):
    send(f'k d {code}'); send(f'k u {code}'); time.sleep(0.3)

def wheel(steps):  # clockwise (next) for positive steps
    for _ in range(abs(steps)):
        send(f'w {-30 if steps > 0 else 30}')
    time.sleep(0.4)

def tap(x, y):
    send(f't d {x} {y}'); send(f't u {x} {y}'); time.sleep(0.4)

def snap(name, wait=0.6):
    time.sleep(wait)
    open(os.path.join(outdir, name + '.raw'), 'wb').write(open(dump, 'rb').read())

time.sleep(1.0)
check(not os.path.exists(root_psx) and os.path.exists(os.path.join(psx, 'games', 'Crash.cue')),
      "PSX Emu's folder at the card's root moved into .emuhub/emus with the player's games")
hub = lambda *p: os.path.join(app, *p)
check(open(hub('q2-n64', 'ROMs', 'Mario.z64')).read() == 'rom' and open(hub('q2-n64', 'SaveGames', 'Mario.eep')).read() == 'save',
      "N64's data at the card's root moves into .emuhub/q2-n64")
for system in ('gb', 'gbc', 'gba', 'nes', 'snes', 'n64', 'pico8', 'atari2600', 'playdate', 'arduboy', 'ngp', 'ipod'):
    check(os.path.isdir(hub('ROMs', system)), 'shared ROM folder inside .emuhub: ' + system)
check(open(hub('ROMs', 'gb', 'Tetris.gb')).read() == 'rom', "the shared library's games at the root move into .emuhub/ROMs")
check(open(hub('ROMs', 'atari2600', 'Pitfall.a26')).read() == 'rom' and open(hub('atari2600', 'Covers', 'Pitfall.jpg')).read() == 'jpg',
      "the Atari 2600's ROMs and covers at the root move into .emuhub (ROMs into the shared library)")
check(open(hub('q2-boy', 'Saves', 'gb', 'Tetris.sav')).read() == 'save' and open(hub('q2-pico8', 'covers', 'celeste.png')).read() == 'png',
      "Pocket Boy's and PICO-8's data at the root move into .emuhub")
check(os.path.exists(hub('emus', 'atari2600', 'q2-atari2600')), "an Atari 2600 at the root moves into .emuhub/emus, though its program names its root folder")
check(not os.path.exists(os.path.join(card, 'ROMs', 'psx')), 'PS1 layout unchanged')
check(os.path.exists(os.path.join(app, 'emus', 'pico8', 'cart.p8')) and not os.path.exists(os.path.join(old, 'emus')),
      "ASCII Turn's emulators moved into .emuhub/emus")
shutil.rmtree(old)  # the player deletes it
check(not os.path.exists(os.path.join(app, '03-gameboycolor.q2m')) and not os.path.exists(os.path.join(app, 'look.q2l')),
      "an older copy's assets in the folder itself are tidied away")
snap('1-consoles')
key(218)  # Centre on the PlayStation: no PSX Emu yet, so Downloads opens at it
check(wait_for(lambda: 'downloads: open at 0' in logtext(), 3, 'Downloads'), 'Centre on a console with nothing installed opens Downloads')
snap('2-downloads-checking', 0.3)
check(wait_for(lambda: 'downloads: check done' in logtext(), 8, 'GitHub check'), 'Downloads asked GitHub on opening')
snap('3-downloads-get', 0.4)
key(218)  # GET
time.sleep(0.5)
snap('4-downloads-installing', 0.2)
check(wait_for(lambda: 'downloads: install done' in logtext(), 10, 'install'), 'GET installed the release')
check(os.path.exists(os.path.join(psx, 'q2-psxemu')) and os.path.exists(os.path.join(psx, 'games', 'Crash.cue')),
      "the release unpacked into emus/psxemu beside the player's games")
snap('5-downloads-installed', 0.4)
key(218)  # the sheet: Play, Uninstall, Cancel
snap('6-sheet', 0.4)
key(218)  # Play
check(wait_for(lambda: os.path.exists(os.path.join(psx, 'started.txt')), 3, 'PSX Emu started'), "the sheet's Play starts the emulator")
time.sleep(0.3)
for m in ['w -40', 'k d 218', 'k u 218', 't d 100 200', 't u 100 200']:
    send(m)
time.sleep(0.3)
started = open(os.path.join(psx, 'started.txt')).read()
check(f'cwd {psx}' in started and 'argv1 plughw:0,0' in started and 'argv2 80' in started,
      'started in its folder with the sound arguments')
send('k d 171'); time.sleep(0.8)  # the fake emulator ends on Play/Pause
rec = open(os.path.join(psx, 'received.txt')).read().split('\n')
check(rec[:5] == ['w -40', 'k d 218', 'k u 218', 't d 100 200', 't u 100 200'], 'input passed on untouched')
check(wait_for(lambda: 'psxemu ended with 0' in logtext(), 3, 'back from PSX Emu'), 'the consoles come back when it ends')
send('k u 171')
snap('7-consoles-after-play', 1.0)
os.unlink(os.path.join(psx, 'started.txt'))
key(218)  # Centre on the PlayStation: PSX Emu now starts straight away
check(wait_for(lambda: os.path.exists(os.path.join(psx, 'started.txt')), 3, 'second start'), 'Centre on an installed console starts its emulator')
time.sleep(0.3); send('k d 171'); time.sleep(0.8); send('k u 171')
check(wait_for(lambda: logtext().count('psxemu ended with 0') == 2, 3, 'second end'), 'back again')
time.sleep(0.6)
tap(49, 40)  # the "..." icon
check(wait_for(lambda: logtext().count('downloads: open at') == 2, 3, 'Downloads by the dots'), 'the dots open Downloads')
key(218)  # the sheet
wheel(1)  # Uninstall
key(218)
snap('8-confirm', 0.4)
wheel(-1)  # from Cancel up to Uninstall
key(218)
time.sleep(0.4)
check(not os.path.exists(os.path.join(psx, 'q2-psxemu')) and os.path.exists(os.path.join(psx, 'games', 'Crash.cue'))
      and os.path.exists(os.path.join(psx, 'bios', 'scph1001.bin')) and not os.path.exists(os.path.join(psx, 'README.txt')),
      "Uninstall took the emulator and kept the player's games and BIOS")
snap('9-uninstalled', 0.4)
tap(326, 40)  # the x
time.sleep(0.4)
wheel(3)  # move to Nintendo 64
key(218)
check(wait_for(lambda: 'downloads: open at 1' in logtext(), 3, 'Downloads at N64'), "Centre on the N64 opens Downloads at N64's row")
time.sleep(0.4)
key(218)  # GET
n64 = os.path.join(app, 'emus', 'n64')
check(wait_for(lambda: logtext().count('downloads: install done') == 2, 10, 'N64 install'), 'GET installed N64')
key(218); key(218)  # the sheet, Play
check(wait_for(lambda: os.path.exists(os.path.join(n64, 'started.txt')), 3, 'N64 started'), 'N64 starts')
time.sleep(0.3)
st = open(os.path.join(n64, 'started.txt')).read()
check(f'cwd {n64}' in st, 'N64 starts from emus/n64')
prog = open(os.path.join(n64, 'q2-n64'), 'rb').read()
check(b'\0/tmp/eh//q2-n64\0/tmp/eh//ROMs/n64\0/mnt/mmc/\0/mnt/mmc/.n64\0/mnt/mmcard\0' in prog and b'\0/mnt/mmc/q2-n64' not in prog,
      "N64's card paths lead into .emuhub; '/mnt/mmc/' itself and hidden folders stay")
check(os.path.realpath('/tmp/eh') == os.path.realpath(app), 'the link they lead through is .emuhub')
check(sorted(os.listdir(card)) == ['.emuhub'], "the card's root holds only .emuhub")
check(sound_log[-1:] == ['take'] and 'argv1 plughw:0,0' in st and 'argv2 80' in st, 'an audio=1 emulator gets the sound from Q2 Pod as its arguments')
send('k d 170'); time.sleep(0.9); send('k u 170')  # Return held: it has no gameview=1, so Emu Hub ends it
check(wait_for(lambda: 'Return held: ending n64' in logtext() and 'n64 ended with 143' in logtext(), 4, 'back from N64'),
      'Return held ends an emulator without gameview=1')
check(wait_for(lambda: sound_log[-1:] == ['back'], 2, 'sound back'), 'and the sound goes back to the music')
snap('11-n64-downloads-after', 0.8)
wheel(-1)  # the Game Boy: Pocket Boy, which also plays the NES
key(218)
check(wait_for(lambda: 'downloads: open at 2' in logtext(), 3, 'Downloads at Pocket Boy'), "Centre on the Game Boy opens Downloads at Pocket Boy's row")
time.sleep(0.4)
key(218)  # GET
boy = os.path.join(app, 'emus', 'boy')
check(wait_for(lambda: logtext().count('downloads: install done') == 3, 10, 'Pocket Boy install'), 'GET installed Pocket Boy from the folder holding q2app')
key(218); key(218)  # the sheet, Play
check(wait_for(lambda: 'audio2' in (open(os.path.join(boy, 'started.txt')).read() if os.path.exists(os.path.join(boy, 'started.txt')) else ''), 5, 'Pocket Boy started'), 'Pocket Boy starts')
st = open(os.path.join(boy, 'started.txt')).read()
prog = open(os.path.join(boy, 'q2-boy'), 'rb').read()
check(b'\0/tmp/eh//q2-boy\0/tmp/eh/\0/tmp/eh//ROMs\0' in prog, "Pocket Boy's card paths lead into .emuhub")
check(sorted(os.listdir(card)) == ['.emuhub'], "the card's root holds only .emuhub")
check('argc 1' in st and 'audio2 plughw:0,0 80' in st, 'an audio=2 emulator asks for the sound itself, through Emu Hub, and gets the answer')
send('k d 171'); time.sleep(0.8); send('k u 171')
check(wait_for(lambda: 'boy ended with 0' in logtext(), 3, 'back from Pocket Boy'), 'back from Pocket Boy')
check(wait_for(lambda: sound_log[-1:] == ['back'] and not os.path.exists('/tmp/q2-boy.audio'), 2, 'sound back'), "it held the sound at its end: Emu Hub gives it back")
# PokeMini: the copy at the root was moved in; GitHub's release differs from it, so it offers UPDATE
mini = os.path.join(app, 'emus', 'pokemini')
check(os.path.exists(os.path.join(mini, 'q2-pokemini')) and not os.path.exists(os.path.join(card, '.pokemini')),
      "PokeMini at the card's root moved into .emuhub/emus/pokemini")
wheel(5)  # from the Game Boy on to the Pokemon mini, the last console
snap('1b-pokemonmini', 1.2)
wheel(1)  # on to J2ME, the last console: Coming soon, with no emulator in the catalogue
snap('1c-j2me', 1.2)
opened = logtext().count('downloads: open')
key(218)
time.sleep(0.6)
check(logtext().count('downloads: open') == opened, 'Centre on J2ME (Coming soon) opens nothing')
wheel(2)  # past Arduboy on to the Neo Geo Pocket: in the catalogue now, Experimental
snap('1d-neogeopocket', 1.2)
key(218)
check(wait_for(lambda: 'downloads: open at 8' in logtext(), 3, 'Downloads at the Neo Geo Pocket'),
      "Centre on the Neo Geo Pocket opens Downloads at its row")
snap('1e-neogeopocket-downloads', 0.6)
key(218)  # GET
ngp = hub('emus', 'neogeopocket')
check(wait_for(lambda: logtext().count('downloads: install done') == 4, 10, 'Neo Geo Pocket install'), 'GET installed the Neo Geo Pocket')
check(os.path.exists(os.path.join(ngp, 'q2-neogeopocket')) and os.path.exists(os.path.join(ngp, 'slot-ngp.q2s')) and
      os.path.exists(os.path.join(ngp, 'licenses', 'RACE-license.txt')) and not os.path.exists(os.path.join(card, '.neogeopocket')),
      'the Neo Geo Pocket installed inside .emuhub/emus/neogeopocket with its insert scene and licence')
check(open(hub('ROMs', 'ngp', 'Sunset Run.ngc')).read() == 'rom' and not os.path.exists(os.path.join(card, 'ROMs', 'ngp')),
      "Neo Geo Pocket ROMs at the card's root move into .emuhub/ROMs/ngp")
check(b'\0/mnt/mmc/.emuhub/q2-neogeopocket\0' in open(os.path.join(ngp, 'q2-neogeopocket'), 'rb').read(),
      "the Neo Geo Pocket's own .emuhub paths are left as they are (no card: hub)")
key(218); key(218)  # the sheet, Play
check(wait_for(lambda: os.path.exists(os.path.join(ngp, 'started.txt')), 5, 'Neo Geo Pocket started'), 'Play starts the Neo Geo Pocket')
st = open(os.path.join(ngp, 'started.txt')).read()
check('cwd ' + ngp in st and 'argv0 ' + os.path.join(ngp, 'q2-neogeopocket') in st,
      'the Neo Geo Pocket runs from its folder, as Q2 Pod would start it')
send('k d 171'); time.sleep(0.8); send('k u 171')
check(wait_for(lambda: 'neogeopocket ended with 0' in logtext(), 3, 'Neo Geo Pocket exit'), 'back from the Neo Geo Pocket')
time.sleep(0.6)
wheel(1)  # on to iPod Games, the last console: Experimental
snap('1f-ipod', 1.2)
key(218)
check(wait_for(lambda: 'downloads: open at 9' in logtext(), 3, 'Downloads at iPod Games'),
      'Centre on iPod Games opens Downloads at its row')
snap('1g-ipod-downloads', 0.6)
key(218)  # GET
ipod = hub('emus', 'ipg-emu')
check(wait_for(lambda: logtext().count('downloads: install done') == 5, 10, 'iPod Games install'),
      'GET installed iPod Games from the prerelease, past its loose .ipg')
check(os.path.exists(os.path.join(ipod, 'q2-ipg-emu')) and os.path.exists(os.path.join(ipod, 'LICENSE')) and
      not os.path.exists(os.path.join(card, '.ipg-emu')), 'iPod Games installed inside .emuhub/emus/ipg-emu')
key(218); key(218)  # the sheet, Play
check(wait_for(lambda: os.path.exists(os.path.join(ipod, 'started.txt')), 5, 'iPod Games started'), 'Play starts iPod Games')
st = open(os.path.join(ipod, 'started.txt')).read()
check('cwd ' + ipod in st and 'argv0 ' + os.path.join(ipod, 'q2-ipg-emu') in st, 'iPod Games runs from its folder')
send('k d 171'); time.sleep(0.8); send('k u 171')
check(wait_for(lambda: 'ipg-emu ended with 0' in logtext(), 3, 'iPod Games exit'), 'back from iPod Games')
check(open(hub('ROMs', 'ipod', 'Bricks.ipg')).read() == 'game', "iPod games in the shared library are left alone")
time.sleep(0.6)
wheel(-4)  # back to the Pokemon mini
time.sleep(1.0)
tap(49, 40)  # the dots: Downloads
time.sleep(0.6)
wheel(5)  # PokeMini, the sixth row
snap('19b-pokemini-update', 0.5)
key(218)  # installed, its button saying UPDATE: the sheet, Play, Update, Uninstall, Cancel
wheel(1)  # Update
key(218)
check(wait_for(lambda: logtext().count('downloads: install done') == 6, 10, 'PokeMini update'), 'Update installed the new PokeMini')
check(b'v0.1.0-beta.1' in open(os.path.join(mini, 'q2-pokemini'), 'rb').read(), "the release's program replaced the old one")
check(b'\0/mnt/mmc/.emuhub/q2-pokemini\0' in open(os.path.join(mini, 'q2-pokemini'), 'rb').read(),
      "PokeMini's own .emuhub paths are left as they are (no card: hub)")
key(218); key(218)  # the sheet, Play
check(wait_for(lambda: os.path.exists(os.path.join(mini, 'started.txt')), 5, 'PokeMini started'), 'PokeMini starts')
check(f'cwd {mini}' in open(os.path.join(mini, 'started.txt')).read(), 'from its folder')
send('k d 171'); time.sleep(0.8); send('k u 171')
check(wait_for(lambda: 'pokemini ended with 0' in logtext(), 3, 'back from PokeMini'), 'back from PokeMini')
time.sleep(0.6)
tap(49, 40)  # Downloads again
time.sleep(0.6)
wheel(5)
key(218)  # the sheet: Play, Uninstall, Cancel
wheel(1)  # Uninstall
key(218)
wheel(-1)  # from Cancel up to Uninstall
key(218)
time.sleep(0.4)
check(not os.path.exists(os.path.join(mini, 'q2-pokemini')) and open(os.path.join(app, 'ROMs', 'pokemini', 'Pinball.min')).read() == 'rom'
      and open(os.path.join(app, 'q2-pokemini', 'Saves', 'pokemini', 'Pinball.eep')).read() == 'eeprom'
      and os.path.exists(os.path.join(app, 'q2-pokemini', 'bios.min')),
      "Uninstall took PokeMini and kept the player's ROMs, saves and BIOS")
tap(326, 40)  # the x
time.sleep(0.4)
wheel(6)  # wrap from Pokemon mini past J2ME, Arduboy, the Neo Geo Pocket and iPod Games to Playdate
snap('20-playdate-experimental')
key(218)
check(wait_for(lambda: 'downloads: open at 6' in logtext(), 3, 'Downloads at Playdate'),
      'Centre on Playdate opens its Downloads row instead of Coming Soon')
snap('21-playdate-experimental-download')
key(218)  # GET
pd = hub('emus', 'playdate')
check(wait_for(lambda: logtext().count('downloads: install done') == 7, 10, 'Playdate install'), 'GET installed Playdate')
prog = open(os.path.join(pd, 'q2-playdate'), 'rb').read()
check(b'\0/tmp/eh//ROMs/playdate\0/tmp/eh//q2-playdate/saves\0./././././././././/q2-playdate-itch\0/mnt/mmc/.emuhub/ROMs/playdate\0' in prog,
      'Playdate legacy paths are relocated without changing its newer shared paths')
check(os.path.exists(os.path.join(pd, 'q2-playdate-itch')) and not os.path.exists(os.path.join(card, '.playdate')),
      'Playdate and its helper are installed inside EmuHub')
key(218); key(218)  # the sheet, Play
check(wait_for(lambda: os.path.exists(os.path.join(pd, 'started.txt')), 5, 'Playdate started'), 'Playdate starts')
send('k d 171'); time.sleep(0.8); send('k u 171')
check(wait_for(lambda: 'playdate ended with 0' in logtext(), 3, 'back from Playdate'), 'back from Playdate')
time.sleep(0.6)
os.unlink(os.path.join(pd, 'started.txt'))
key(218)
check(wait_for(lambda: os.path.exists(os.path.join(pd, 'started.txt')), 5, 'Playdate direct launch'), 'Centre on installed Playdate launches it')
send('k d 171'); time.sleep(0.8); send('k u 171')
check(wait_for(lambda: logtext().count('playdate ended with 0') == 2, 3, 'second Playdate exit'), 'Playdate returns to the console row')
time.sleep(0.6)
tap(49, 40)
time.sleep(0.6)
wheel(6)
key(218)
wheel(1)
key(218)
wheel(-1)
key(218)
time.sleep(0.4)
check(not os.path.exists(os.path.join(pd, 'q2-playdate')) and
      open(hub('ROMs', 'playdate', 'Test.pdx', 'pdxinfo')).read() == 'game' and
      open(hub('q2-playdate', 'saves', 'Test', 'data')).read() == 'save',
      'Playdate uninstall preserves shared games and saves')
tap(326, 40)
time.sleep(0.4)
wheel(-4)  # Playdate -> PSX -> iPod Games -> Neo Geo Pocket -> Arduboy
snap('22-arduboy')
key(218)
check(wait_for(lambda: 'downloads: open at 7' in logtext(), 3, 'Downloads at Arduboy'),
      'Centre on Arduboy opens Downloads')
key(218)
ardu = hub('emus', 'arduboy')
check(wait_for(lambda: logtext().count('downloads: install done') == 8, 10, 'Arduboy install'),
      'GET installed Arduboy')
check(os.path.exists(os.path.join(ardu, 'q2-arduboy')) and not os.path.exists(os.path.join(card, '.arduboy')),
      'Arduboy single executable installed inside EmuHub')
check(os.path.exists(os.path.join(ardu, 'licenses', 'Ardens-MIT.txt')) and
      open(os.path.join(ardu, 'q2-arduboy'), 'rb').read() != b'OLD BROKEN BUILD',
      'newer Arduboy prerelease selected even when old stable is listed first')
key(218); key(218)
check(wait_for(lambda: os.path.exists(os.path.join(ardu, 'started.txt')), 5, 'Arduboy launch'), 'Play starts Arduboy')
started = open(os.path.join(ardu, 'started.txt')).read()
check('env Q2_ARDUBOY_DATA=' + hub('q2-arduboy') in started and
      'env Q2_ARDUBOY_ROMS=' + hub('ROMs', 'arduboy') in started, 'Arduboy receives shared data and ROM paths')
send('k d 171'); time.sleep(0.8); send('k u 171')
check(wait_for(lambda: 'arduboy ended with 0' in logtext(), 3, 'Arduboy exit'), 'Arduboy returns to launcher')
check('arduboy: first frame ready' in logtext(), 'Arduboy acknowledges its first frame')
time.sleep(0.6)
open(os.path.join(ardu, 'hang-startup'), 'w').close()
key(218)
check(wait_for(lambda: 'arduboy: startup timed out' in logtext(), 12, 'Arduboy startup timeout'),
      'an unresponsive Arduboy startup is detected')
check(wait_for(lambda: 'arduboy ended with 143' in logtext(), 5, 'Arduboy timeout recovery'),
      'the launcher terminates the stalled child and recovers')
check(wait_for(lambda: sound_log[-1:] == ['back'], 3, 'sound restored after timeout'),
      'sound returns to the player after startup timeout')
os.unlink(os.path.join(ardu, 'hang-startup'))
time.sleep(0.6)
tap(49, 40)
time.sleep(0.6)
wheel(7)
key(218); wheel(1); key(218); wheel(-1); key(218)
time.sleep(0.4)
check(not os.path.exists(os.path.join(ardu, 'q2-arduboy')) and
      open(hub('ROMs', 'arduboy', 'Test.hex')).read() == 'game' and
      open(hub('q2-arduboy', 'Saves', 'Test.sav')).read() == 'save',
      'Arduboy uninstall preserves shared ROMs and saves')
tap(326, 40)
time.sleep(0.4)
wheel(6)  # Arduboy -> Neo Geo Pocket -> iPod Games -> PSX -> Playdate -> Game Boy -> N64
tap(326, 40)  # inspect
snap('12-inspect', 1.0)
def frame():
    time.sleep(0.15)
    return open(dump, 'rb').read()
for x in range(150, 230, 10):  # a drag turns it: then it holds still for 3 s
    send(f't {"d" if x == 150 else "m"} {x} 160')
send('t u 230 160')
time.sleep(0.4)
f1 = frame(); time.sleep(1.2); f2 = frame()
check(f1 == f2, 'after a drag the spin holds')
time.sleep(2.0); f3 = frame(); time.sleep(0.5); f4 = frame()
check(f3 != f4, 'and spins again 3 s after the drag')
tap(49, 40)  # the ?: the Nintendo 64's history
snap('13-history', 0.8)
for _ in range(6):
    send('w -40')
snap('14-history-scrolled', 0.6)
key(170)  # Return closes the history, not inspect
snap('15-history-closed', 0.6)
key(218)  # Centre: pause
time.sleep(0.8)
fs = [frame() for _ in range(4)]  # (a dump caught mid-write can differ: any two alike in a row is still)
check(any(fs[k] == fs[k + 1] for k in range(3)), 'Centre pauses the spin while inspecting')
key(170)  # Return: out of inspect
time.sleep(0.8); f1 = frame(); time.sleep(0.6); f2 = frame()
check(f1 != f2, 'leaving inspect spins again after a pause')
tap(49, 40)  # the dots: Downloads
tap(49, 40)  # the gear: Settings
snap('16-settings', 0.5)
key(218)  # Centre: hide uninstalled emulators
check(open(os.path.join(app, 'settings.cfg')).read().count('hide_uninstalled=1\n'), 'the setting is saved')
snap('17-settings-on', 0.4)
wheel(1)  # Background
key(218)  # Sand (the default) -> Slate
check('background=Slate' in open(os.path.join(app, 'settings.cfg')).read(), 'the background is saved')
snap('17b-settings-sand', 0.4)
key(170)  # back to Downloads
snap('18-downloads-gear', 0.4)
key(170)  # back to the row: only the N64 is installed now
check(wait_for(lambda: 'row: 6 of 12 consoles' in logtext(), 3, 'the row filtered'), 'the row shows only consoles with an emulator installed (N64, Pocket Boy\'s Game Boy and NES, the Neo Geo Pocket and iPod Games)')
snap('19-row-filtered', 1.0)
send('k d 170')  # Return: quit
check(wait_for(lambda: proc.poll() is not None, 3, 'quit'), 'Return quits')
txt = logtext()
check('differed from the whole frame' in txt and ', 0 differed' in txt, 'every frame shown was the whole frame')
import re as _re
check(any(int(n) > 0 for n in _re.findall(r'\((\d+) unchanged frames not drawn\)', txt)), 'frames with nothing changed are not drawn')
if proc.poll() is None:
    proc.terminate()
print(txt[-1500:])
fw_stop.set()
if had_caps is None: os.unlink(CAPS)
else: open(CAPS, 'w').write(had_caps)
shutil.rmtree(tmp, ignore_errors=True)
print('\nFAILED: ' + '; '.join(fails) if fails else '\nall passed')
sys.exit(1 if fails else 0)
