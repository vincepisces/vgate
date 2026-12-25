"""Run inside the BT panel's Python runtime. Never edit the sites DB directly."""
import os
import sys

os.chdir('/www/server/panel')
sys.path.insert(0, os.getcwd())
sys.path.insert(0, os.path.abspath('class'))
import public
from projectModel.goModel import main

mode, host = sys.argv[1:]
model = main()
exe = '/opt/vgate/web/vgate'
args = public.dict_obj()
fields = dict(project_name='vgate', project_exe=exe, project_cmd=exe,
              project_ps='vgate VPN 管理面板', port=8787, run_user='vgate',
              bind_extranet=0, domains=[], release_firewall=0, is_power_on=1,
              env_file='', env_list=[{'k': 'VGATE_DATA', 'v': '/var/lib/vgate'},
                                     {'k': 'VGATE_HOST', 'v': host}])
for k, v in fields.items():
    setattr(args, k, v)
project = model.get_project_find('vgate')
if project:
    config = project['project_config']
    for k in ('project_exe', 'project_cmd', 'run_user', 'port', 'env_list',
              'env_file', 'bind_extranet', 'is_power_on'):
        if config.get(k) != fields[k]:
            sys.exit(f'Existing BT project differs: {k}; check Go projects before updating')
if mode == 'check':
    sys.exit(0)
if mode == 'deploy':
    result = model.restart_project(args) if project else model.create_project(args)
    if not result.get('status'):
        sys.exit('BT Go project operation failed: ' + str(result.get('msg', 'see BT logs')))
project = model.get_project_find('vgate')
if not project or not model.get_project_run_state(project_name='vgate'):
    sys.exit('BT Go project is not running; check /www/wwwlogs/go/vgate.log')
config = project['project_config']
print('BT Go project:', project['name'], 'running, port:', config['port'],
      'user:', config['run_user'], 'autostart:', config['is_power_on'])
