const screen = document.querySelector('#screen');
const nav = document.querySelector('#nav');
const identity = document.querySelector('#identity');
const dialog = document.querySelector('#dialog');
const dialogContent = document.querySelector('#dialog-content');
const notice = document.querySelector('#notice');
const locationLabel = document.querySelector('#location');
const accessLabel = document.querySelector('#access');
let token = '';
let profile;
let tab = 'vaults';
let session = 0;
let renderVersion = 0;

function el(tag, text, className) {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  if (className) node.className = className;
  return node;
}

function message(text = '') {
  notice.textContent = text;
  notice.hidden = !text;
}

function button(text, action, style) {
  const node = el('button', text, style);
  node.type = 'button';
  node.onclick = async () => {
    const current = session;
    node.disabled = true;
    message();
    try { await action(); }
    catch (error) { if (current === session) message(error.message); }
    finally { node.disabled = false; }
  };
  return node;
}

async function api(path, method = 'GET', body, headers = {}) {
  const current = session;
  const response = await fetch('/v1/' + path, {
    method,
    headers: { ...headers, Authorization: 'Bearer ' + token, ...(body === undefined ? {} : { 'Content-Type': 'application/json' }) },
    body: body === undefined ? undefined : JSON.stringify(body)
  });
  const data = response.status === 204 ? undefined : await response.json();
  if (current !== session) throw new Error('Sessão encerrada.');
  if (!response.ok) throw new Error(data?.error || 'Não foi possível concluir a operação.');
  return data;
}

function header(title, description, action) {
  const root = el('header', undefined, 'hero');
  const text = el('div');
  text.append(el('h1', title), el('p', description));
  root.append(text);
  if (action) root.append(action);
  return root;
}

function row(title, description, actions, tags = [], className = 'row') {
  const root = el('article', undefined, className);
  const text = el('div');
  text.append(el('h2', title));
  if (description) text.append(el('p', description));
  for (const [label, live] of tags) text.append(el('span', label, live ? 'badge live' : 'badge'));
  const controls = el('div', undefined, 'actions');
  controls.append(...actions);
  root.append(text, controls);
  return root;
}

function open(title, content) {
  document.querySelector('#dialog-title').textContent = title;
  dialogContent.replaceChildren(content);
  if (!dialog.open) dialog.showModal();
}
document.querySelector('#close').onclick = () => dialog.close();
dialog.addEventListener('close', () => { if (!dialog.open) dialogContent.replaceChildren(); });

const identifierRules = 'Use de 1 a 64 caracteres. Comece com uma letra minúscula ou um número. Depois, use letras de a a z, números, hífen (-) ou sublinhado (_). Separe palavras com hífen ou sublinhado.';

function identifierInput(input, example, description) {
  input.pattern = '[a-z0-9][a-z0-9_\\-]{0,63}';
  input.maxLength = 64;
  input.autocapitalize = 'none';
  input.autocomplete = 'off';
  input.spellcheck = false;
  input.placeholder = example;
  input.title = identifierRules;
  input.setAttribute('aria-describedby', description);
}

function identifierHelp(usage, example) {
  const help = el('div', undefined, 'identifier-help');
  help.append(el('p', usage));
  const rules = el('p', identifierRules + ' Exemplo: ');
  rules.append(el('code', example));
  help.append(rules);
  return help;
}

function form(fields, label, save) {
  const root = el('form');
  for (const field of fields) {
    const [name, caption, type = 'text', value = '', details] = field;
    const label = el('label', caption);
    const input = el(type === 'textarea' || type === 'select' ? type : 'input');
    input.name = name;
    if (type === 'select') {
      input.setAttribute('aria-label', caption);
      for (const [value, label] of details) input.add(new Option(label, value));
    } else {
      if (type !== 'textarea') input.type = type;
      input.required = name !== 'description';
    }
    input.value = value;
    if (name === 'hours') { input.min = 1; input.max = 2160; }
    if (type === 'password') input.autocomplete = 'off';
    label.append(input);
    const group = el('div', undefined, 'form-field');
    group.append(label);
    if (details && type !== 'select') {
      const help = identifierHelp(details.usage, details.example);
      help.id = 'naming-' + name;
      identifierInput(input, details.example, help.id);
      group.append(help);
    }
    root.append(group);
  }
  const error = el('p');
  error.setAttribute('role', 'alert');
  const submit = el('button', label, 'primary');
  root.append(error, submit);
  root.onsubmit = async event => {
    event.preventDefault();
    const current = session;
    submit.disabled = true;
    error.textContent = '';
    try { await save(Object.fromEntries(new FormData(root))); }
    catch (failure) { if (current === session) error.textContent = failure.message; }
    finally { submit.disabled = false; }
  };
  return root;
}

function signIn() {
  session++;
  document.body.dataset.mode = 'login';
  token = '';
  profile = undefined;
  tab = 'vaults';
  if (dialog.open) dialog.close();
  nav.replaceChildren();
  identity.replaceChildren();
  message();
  const box = el('div', undefined, 'login');
  const art = el('div', undefined, 'login-art');
  art.setAttribute('aria-hidden', 'true');
  art.append(el('div', undefined, 'glass-tile'));
  const content = el('div', undefined, 'login-content');
  content.append(header('Seu cofre de credenciais', 'Entre com o token fornecido pela sua equipe.'));
  const login = form([['token', 'Token de acesso', 'password']], 'Entrar', async fields => {
    token = fields.token.trim();
    try { profile = await api('me'); }
    catch (error) { token = ''; throw error; }
    tab = profile.role === 'admin' ? 'vaults' : 'secrets';
    try { await render(); }
    catch (error) { signIn(); message(error.message); }
  });
  login.className = 'card';
  content.append(login);
  box.append(art, content);
  screen.replaceChildren(box);
}

function shell(entries) {
  document.body.dataset.mode = profile.role;
  const current = entries.find(([id]) => id === tab);
  locationLabel.textContent = (profile.role === 'admin' ? 'Administração' : 'Área do colaborador') + ' / ' + current[1];
  accessLabel.textContent = profile.role === 'admin' ? 'Acesso administrativo' : 'Acesso individual';
  const account = el('div', undefined, 'account');
  const accountText = el('div');
  accountText.append(el('div', profile.label));
  if (profile.sector) accountText.append(el('p', profile.sector));
  account.append(el('span', Array.from(profile.label)[0]?.toUpperCase() || 'S', 'initial'), accountText);
  identity.replaceChildren(account, button('Sair', signIn, 'quiet'));
  nav.replaceChildren(...entries.map(([id, label, icon]) => {
    const link = button('', async () => { tab = id; await render(); }, 'quiet');
    const glyph = el('span', icon, 'nav-icon');
    glyph.setAttribute('aria-hidden', 'true');
    link.append(glyph, document.createTextNode(label));
    if (tab === id) link.setAttribute('aria-current', 'page');
    return link;
  }));
}

function metrics(entries) {
  const root = el('div', undefined, 'metrics');
  for (const [label, count] of entries) {
    const card = el('div', undefined, 'metric');
    card.append(el('p', label), el('strong', String(count)));
    root.append(card);
  }
  return root;
}

function inventory(title, nodes, placeholder, empty, style = 'inventory') {
  const section = el('section');
  const toolbar = el('div', undefined, 'section-head');
  const search = el('input', undefined, 'search');
  search.type = 'search';
  search.placeholder = placeholder;
  search.setAttribute('aria-label', placeholder);
  toolbar.append(el('h2', title), search);
  const list = el('div', undefined, style);
  list.append(...nodes);
  const feedback = el('p', empty, 'card empty');
  feedback.setAttribute('role', 'status');
  feedback.hidden = nodes.length > 0;
  search.disabled = !nodes.length;
  search.oninput = () => {
    const query = search.value.trim().toLocaleLowerCase('pt-BR');
    for (const node of nodes) node.hidden = !node.dataset.search.includes(query);
    feedback.textContent = 'Nenhum resultado para a busca.';
    feedback.hidden = nodes.some(node => !node.hidden);
  };
  section.append(toolbar, list, feedback);
  return section;
}

function countLabel(number, singular, plural) {
  return number + ' ' + (number === 1 ? singular : plural);
}

function searchable(node, ...values) {
  node.dataset.search = values.join(' ').toLocaleLowerCase('pt-BR');
  return node;
}

function renderIntegration() {
  const options = el('div', undefined, 'stack');
  const examples = [
    ['PowerShell · Processo da skill',
      'O comando substitui a variável para o programa iniciado e seus subprocessos.',
      '$env:SHIELD_URL = "' + location.origin + '"\n.\\shield.exe exec --field senha VERCEL_PASSWORD financeiro vercel -- .\\minha-skill.exe'],
    ['PowerShell · Perfil do Windows',
      'Grava o valor no perfil do usuário. Reabra o terminal para carregar a atualização.',
      '.\\shield.exe env set --field senha VERCEL_PASSWORD financeiro vercel']
  ];
  for (const [title, description, snippet] of examples) {
    const card = el('section', undefined, 'card stack');
    card.append(el('h2', title), el('p', description), el('pre', snippet), button('Copiar comando', () => copy(snippet), 'quiet'));
    options.append(card);
  }
  screen.replaceChildren(header('Integração com skills', 'Configure SHIELD_USER_TOKEN no ambiente e escolha onde disponibilizar o segredo.'), options);
}

async function render() {
  const version = ++renderVersion;
  if (profile.role === 'member') {
    if (tab === 'integration') {
      shell([['secrets','Credenciais','▤'],['integration','Integração','›_']]);
      renderIntegration();
      return;
    }
    const secrets = await api('secrets');
    if (version !== renderVersion) return;
    shell([['secrets','Credenciais','▤'],['integration','Integração','›_']]);
    const cards = secrets.map(entry => {
      const path = `vaults/${entry.vault}/secrets/${entry.name}`;
      return searchable(row(entry.name, entry.vault, [
        button('Revelar', async () => {
          const data = await api(path);
          if (data.fields) showFields(entry.name, data.fields);
          else showValue(entry.name, data.value, 'Copiar valor');
        }, 'primary'),
        button('Copiar endpoint', () => copy(location.origin + '/v1/' + path), 'quiet')
      ], [[entry.kind], [countLabel(entry.field_names?.length || 1, 'campo', 'campos')]], 'row resource'), entry.name, entry.vault, entry.kind, ...(entry.field_names || []));
    });
    screen.replaceChildren(
      header('Credenciais', 'O acesso compartilhado com você, reunido em um só lugar.', button('Integrar uma skill', async () => { tab = 'integration'; await render(); }, 'primary')),
      metrics([['Credenciais disponíveis', secrets.length], ['Cofres com acesso', new Set(secrets.map(entry => entry.vault)).size]]),
      inventory('Credenciais publicadas', cards, 'Buscar credenciais', 'Nenhuma credencial foi publicada para você.', 'tiles')
    );
    return;
  }

  const state = await api('admin/state');
  if (version !== renderVersion) return;
  shell([['vaults','Cofres','▤'],['members','Colaboradores','◎'],['sectors','Setores','◫']]);
  if (tab === 'vaults') renderVaults(state);
  else if (tab === 'members') renderMembers(state);
  else renderSectors(state);
}

async function copy(value) {
  await navigator.clipboard.writeText(value);
  message('Copiado para a área de transferência.');
}

function showValue(title, value, label, explanation) {
  const content = el('div', undefined, 'stack');
  if (explanation) content.append(el('p', explanation));
  const feedback = el('p');
  feedback.setAttribute('role', 'status');
  content.append(el('pre', value), button(label, async () => {
    await navigator.clipboard.writeText(value);
    feedback.textContent = 'Copiado.';
  }, 'primary'), feedback);
  open(title, content);
}

function showFields(title, fields) {
  const content = el('div', undefined, 'stack');
  const feedback = el('p');
  feedback.setAttribute('role', 'status');
  for (const [key, value] of Object.entries(fields)) {
    const item = el('section', undefined, 'field-view');
    const details = el('div', undefined, 'field-details');
    const display = el('code', '••••••••');
    details.append(el('h3', key), display);
    const controls = el('div', undefined, 'actions');
    const reveal = button('Mostrar', () => {
      const visible = reveal.getAttribute('aria-pressed') === 'true';
      display.textContent = visible ? '••••••••' : value;
      reveal.textContent = visible ? 'Mostrar' : 'Ocultar';
      reveal.setAttribute('aria-pressed', String(!visible));
    }, 'quiet');
    reveal.setAttribute('aria-pressed', 'false');
    const copyField = button('Copiar', async () => {
      try {
        await navigator.clipboard.writeText(value);
        feedback.textContent = key + ' copiado.';
      } catch {
        feedback.textContent = 'Não foi possível copiar. Mostre o campo para selecionar o valor.';
      }
    });
    controls.append(reveal, copyField);
    item.append(details, controls);
    content.append(item);
  }
  content.append(feedback);
  open(title, content);
}

function editFields(vault, entry) {
  const fieldset = el('fieldset', undefined, 'field-editor');
  const legend = el('legend', 'Campos');
  const rows = el('div', undefined, 'stack');
  const errorText = el('p', undefined, 'field-hint');
  const add = button('+ Adicionar campo', () => appendField()?.focus(), 'quiet');
  const fieldHelp = identifierHelp('O nome do campo identifica um valor dentro desta credencial. Escolha um nome diferente para cada campo. Na API, use ?field=client_id. Na CLI, use --field client_id.', 'client_id');
  fieldHelp.id = 'naming-secret-fields';
  fieldset.append(legend, fieldHelp, rows, add);
  const editor = form([
    ...(!entry ? [['id', 'Identificador da credencial', 'text', '', { example: 'api-pagamentos', usage: 'Nome técnico e único dentro deste cofre. Ele aparece no caminho /v1/vaults/' + vault + '/secrets/api-pagamentos e no comando da CLI. O identificador fica fixo após salvar.' }]] : []),
    ['kind', 'Tipo', 'text', entry?.kind || 'login', { example: 'api-key', usage: 'Etiqueta para classificar a credencial. Use, por exemplo, login ou api-key.' }]
  ], 'Salvar credencial', async data => {
    const fields = Object.create(null);
    for (const row of rows.children) {
      const key = row.querySelector('[data-key]').value.trim();
      const value = row.querySelector('[data-value]').value;
      if (Object.hasOwn(fields, key)) throw new Error('Cada campo deve ter um nome diferente.');
      fields[key] = value || null;
    }
    const payload = { kind: data.kind, fields };
    if (entry && !entry.field_names && Object.keys(fields).length === 1 && fields.value !== null && fields.value !== undefined) {
      delete payload.fields;
      payload.value = fields.value;
    }
    await save(`secrets/${vault}/${entry?.name || data.id}`, 'PUT', payload, !entry);
  });
  editor.insertBefore(fieldset, editor.lastElementChild.previousElementSibling);
  if (entry) {
    errorText.textContent = 'Deixe o valor em branco para manter um campo existente. Remover um campo o exclui ao salvar.';
    fieldset.insertBefore(errorText, rows);
  }
  function appendField(existing = '') {
    if (rows.children.length >= 20) return;
    const item = el('div', undefined, 'field-row');
    const keyLabel = el('label', 'Nome do campo');
    const valueLabel = el('label', 'Valor');
    const key = el('input');
    const value = el('textarea');
    key.dataset.key = '';
    key.required = true;
    identifierInput(key, 'client_id', fieldHelp.id);
    key.value = existing;
    key.readOnly = Boolean(existing);
    value.dataset.value = '';
    value.required = !existing;
    value.rows = 1;
    value.placeholder = existing ? 'Manter valor atual' : 'Digite o valor';
    value.autocomplete = 'off';
    value.spellcheck = false;
    keyLabel.append(key);
    valueLabel.append(value);
    const removeField = button('×', () => {
      item.remove();
      refreshFieldControls();
    }, 'quiet danger');
    if (existing) removeField.setAttribute('aria-label', 'Remover campo ' + existing);
    else removeField.setAttribute('aria-label', 'Remover campo');
    item.append(keyLabel, valueLabel, removeField);
    rows.append(item);
    refreshFieldControls();
    return key;
  }
  function refreshFieldControls() {
    add.disabled = rows.children.length >= 20;
    for (const row of rows.children) row.querySelector('button').hidden = rows.children.length === 1;
  }
  for (const name of entry?.field_names || (entry ? ['value'] : [''])) appendField(name);
  open(entry?.name || 'Nova credencial', editor);
}

async function save(path, method, body, create = false) {
  await api('admin/' + path, method, body, create ? { 'If-None-Match': '*' } : {});
  await render();
  dialog.close();
}

function remove(path, description) {
  if (confirm(description)) return save(path, 'DELETE');
}

function renderVaults(state) {
  const groups = [];
  const byVault = Object.groupBy(state.secrets, entry => entry.vault);
  const editVault = vault => open(vault ? 'Editar cofre' : 'Novo cofre', form([
    ...(!vault ? [['id', 'Identificador do cofre', 'text', '', { example: 'financeiro', usage: 'Nome técnico e único do cofre. Ele aparece nas rotas da API e nos comandos da CLI. O identificador fica fixo após salvar.' }]] : []),
    ['description', 'Descrição', 'textarea', vault?.description]
  ], 'Salvar cofre', data => save('vaults/' + (vault?.id || data.id), 'PUT', { description: data.description }, !vault)));
  const editSecret = (vault, entry) => editFields(vault, entry);
  for (const vault of state.vaults) {
    const group = el('section', undefined, 'group');
    const entries = byVault[vault.id] || [];
    const title = row(vault.id, vault.description, [
      button('Nova credencial', () => editSecret(vault.id), 'primary'),
      button('Editar cofre', () => editVault(vault)),
      button('Excluir cofre', () => remove('vaults/' + vault.id, 'Excluir este cofre vazio?'), 'quiet danger')
    ], [[countLabel(entries.length, 'credencial', 'credenciais')]]);
    title.classList.add('vault-title');
    group.append(title);
    for (const entry of entries) {
      const path = `secrets/${vault.id}/${entry.name}`;
      const item = row(entry.name, '', [
        button(entry.published ? 'Despublicar' : 'Publicar', () => save(path, 'PATCH', { published: !entry.published })),
        button('Editar', () => editSecret(vault.id, entry)),
        button('Excluir', () => remove(path, 'Excluir a credencial e suas permissões?'), 'quiet danger')
      ], [[entry.kind], [countLabel(entry.field_names?.length || 1, 'campo', 'campos')], [entry.published ? 'Publicada' : 'Rascunho', entry.published]]);
      item.classList.add('secret-row');
      group.append(item);
    }
    groups.push(searchable(group, vault.id, vault.description, ...entries.flatMap(entry => [entry.name, entry.kind, ...(entry.field_names || [])])));
  }
  screen.replaceChildren(
    header('Cofres', 'Organize e publique as credenciais usadas pelas skills.', button('Novo cofre', () => editVault(), 'primary')),
    metrics([['Cofres', state.vaults.length], ['Credenciais', state.secrets.length], ['Publicadas', state.secrets.filter(entry => entry.published).length]]),
    inventory('Seus cofres', groups, 'Buscar cofres ou credenciais', 'Crie um cofre para organizar suas credenciais.')
  );
}

function issueToken(member) {
  const editor = form([
    ['duration', 'Validade do token', 'select', 'timed', [['timed', 'Definir duração'], ['permanent', 'Sem expiração']]],
    ['hours', 'Validade em horas', 'number', '168']
  ], 'Emitir token', async data => {
    const body = data.duration === 'permanent' ? { permanent: true } : { hours: Number(data.hours) };
    const result = await api('admin/members/' + member.id + '/token', 'POST', body);
    showValue('Token de ' + member.label, result.token, 'Copiar token', 'Copie agora e compartilhe por um canal seguro. A emissão revoga o token anterior.');
    await render();
  });
  const duration = editor.elements.duration;
  const hours = editor.elements.hours;
  const hint = el('p', 'O token permanece válido até ser revogado ou substituído.', 'field-hint');
  hint.hidden = true;
  editor.insertBefore(hint, editor.lastElementChild.previousElementSibling);
  duration.onchange = () => {
    const permanent = duration.value === 'permanent';
    hours.disabled = permanent;
    hours.closest('.form-field').hidden = permanent;
    hint.hidden = !permanent;
  };
  open('Token de ' + member.label, editor);
}

function renderMembers(state) {
  const cards = [];
  const byMember = Object.groupBy(state.grants, grant => grant.member);
  const bySector = Object.groupBy(state.sector_grants, grant => grant.sector);
  const sectors = new Map(state.sectors.map(sector => [sector.id, sector.label]));
  const now = new Date();
  const editMember = member => open(member ? 'Editar colaborador' : 'Novo colaborador', form([
    ...(!member ? [['id', 'Identificador do colaborador', 'text', '', { example: 'mateus-silva', usage: 'Nome técnico e único usado para associar permissões e tokens. O identificador fica fixo após salvar. O campo Nome abaixo é o que aparece para a pessoa.' }]] : []),
    ['label', 'Nome', 'text', member?.label],
    ['sector', 'Setor', 'select', member?.sector || '', [['', 'Sem setor'], ...sectors]]
  ], 'Salvar colaborador', data => save('members/' + (member?.id || data.id), 'PUT', { label: data.label, sector: data.sector }, !member)));
  for (const member of state.members) {
    const path = 'members/' + member.id;
    const grants = byMember[member.id] || [];
    const inherited = member.sector ? bySector[member.sector] || [] : [];
    const sectorLabel = sectors.get(member.sector);
    const expiry = member.expires && new Date(member.expires);
    const tokenStatus = !member.has_token ? 'Sem token' : !expiry ? 'Token sem expiração' : expiry > now ? 'Expira em ' + expiry.toLocaleString('pt-BR') : 'Token expirado';
    cards.push(searchable(row(member.label, member.id + ' · ' + tokenStatus, [
      button('Permissões', () => permissions(member.label, state.secrets, grants, 'grants/' + member.id, inherited, sectorLabel)),
      button(member.has_token ? 'Substituir token' : 'Emitir token', () => issueToken(member)),
      ...(member.has_token ? [button('Revogar token', () => remove(path + '/token', 'Revogar o token deste colaborador?'))] : []),
      button('Editar', () => editMember(member)),
      button('Excluir', () => remove(path, 'Excluir o colaborador, o token e suas permissões?'), 'quiet danger')
    ], [[sectorLabel || 'Sem setor'], [countLabel(grants.length, 'permissão individual', 'permissões individuais')], ...(inherited.length ? [[countLabel(inherited.length, 'acesso do setor', 'acessos do setor'), true]] : [])]), member.label, member.id, sectorLabel));
  }
  screen.replaceChildren(
    header('Colaboradores', 'Associe cada pessoa a um setor e complemente o acesso com permissões individuais.', button('Novo colaborador', () => editMember(), 'primary')),
    metrics([['Colaboradores', state.members.length], ['Tokens ativos', state.members.filter(member => member.has_token && (!member.expires || new Date(member.expires) > now)).length], ['Permissões individuais', state.grants.length]]),
    inventory('Pessoas', cards, 'Buscar colaboradores ou setores', 'Cadastre um colaborador para distribuir acessos individuais.')
  );
}

function renderSectors(state) {
  const grants = Object.groupBy(state.sector_grants, grant => grant.sector);
  const members = Object.groupBy(state.members.filter(member => member.sector), member => member.sector);
  const edit = sector => open(sector ? 'Editar setor' : 'Novo setor', form([
    ...(!sector ? [['id', 'Identificador do setor', 'text', '', { example: 'engenharia', usage: 'Nome técnico e único do setor. O identificador fica fixo após salvar.' }]] : []),
    ['label', 'Nome', 'text', sector?.label]
  ], 'Salvar setor', data => save('sectors/' + (sector?.id || data.id), 'PUT', { label: data.label }, !sector)));
  const cards = state.sectors.map(sector => {
    const access = grants[sector.id] || [];
    const people = members[sector.id] || [];
    return searchable(row(sector.label, sector.id, [
      button('Credenciais do setor', () => permissions(sector.label, state.secrets, access, 'sector-grants/' + sector.id), 'primary'),
      button('Editar', () => edit(sector)),
      button('Excluir', () => remove('sectors/' + sector.id, 'Excluir o setor e remover o acesso herdado de todos os seus colaboradores?'), 'quiet danger')
    ], [[countLabel(people.length, 'colaborador', 'colaboradores')], [countLabel(access.length, 'credencial', 'credenciais')]]), sector.label, sector.id);
  });
  screen.replaceChildren(
    header('Setores', 'Escolha as credenciais que os colaboradores de cada setor podem consultar.', button('Novo setor', () => edit(), 'primary')),
    inventory('Setores cadastrados', cards, 'Buscar setores', 'Crie um setor para compartilhar um conjunto de credenciais com a equipe.')
  );
}

function permissions(label, secrets, grants, scope, inherited = [], sectorLabel) {
  const content = el('div', undefined, 'stack');
  if (sectorLabel) content.append(el('p', 'Os acessos de ' + sectorLabel + ' somam-se às permissões individuais.'));
  const granted = new Set(grants.map(grant => grant.vault + '/' + grant.name));
  const inheritedKeys = new Set(inherited.map(grant => grant.vault + '/' + grant.name));
  const rows = secrets.map(entry => {
    const key = entry.vault + '/' + entry.name;
    const allowed = granted.has(key);
    const inheritedAccess = inheritedKeys.has(key);
    const feedback = el('p');
    feedback.setAttribute('role', 'status');
    const toggle = button(allowed ? 'Revogar' : 'Conceder', async () => {
      const revoke = toggle.getAttribute('aria-pressed') === 'true';
      try {
        await api('admin/' + scope + '/' + key, revoke ? 'DELETE' : 'PUT');
        toggle.textContent = revoke ? 'Conceder' : 'Revogar';
        toggle.setAttribute('aria-pressed', String(!revoke));
        feedback.textContent = revoke && inheritedAccess ? 'Acesso individual revogado. O acesso do setor continua ativo.' : revoke ? 'Acesso revogado.' : 'Acesso concedido.';
        await render();
      } catch (error) { feedback.textContent = error.message; }
    }, 'quiet');
    toggle.setAttribute('aria-pressed', String(allowed));
    const item = el('div', undefined, 'stack');
    item.append(row(entry.name, entry.vault, [toggle], [
      [entry.published ? 'Publicada' : 'Rascunho', entry.published],
      ...(inheritedAccess ? [['Herdada do setor', true]] : [])
    ]), feedback);
    return searchable(item, entry.name, entry.vault);
  });
  content.append(inventory('Credenciais', rows, 'Buscar credenciais', 'Cadastre uma credencial para conceder acesso.'));
  open('Permissões de ' + label, content);
}

signIn();
