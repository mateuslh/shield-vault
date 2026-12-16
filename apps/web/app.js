const screen = document.querySelector('#screen');
const nav = document.querySelector('#nav');
const identity = document.querySelector('#identity');
const dialog = document.querySelector('#dialog');
const dialogContent = document.querySelector('#dialog-content');
const notice = document.querySelector('#notice');
const locationLabel = document.querySelector('#location');
const accessLabel = document.querySelector('#access');
let profile;
let session = 0;
let section = 'vaults';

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
    headers: { 'X-Vault-Session': '1', ...headers, ...(body === undefined ? {} : { 'Content-Type': 'application/json' }) },
    body: body === undefined ? undefined : JSON.stringify(body)
  });
  const data = response.status === 204 ? undefined : await response.json();
  if (current !== session) throw new Error('Sessão encerrada.');
  if (!response.ok) {
    if (response.status === 401 && profile) {
      signIn();
      message('Sua sessão terminou. Entre novamente.');
    }
    const error = new Error(data?.error || 'Não foi possível concluir a operação.');
    error.status = response.status;
    throw error;
  }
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

function detailHeader(title, description, action) {
  const root = header(title, description, action);
  root.classList.add('detail-hero');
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
  submit.type = 'submit';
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
  profile = undefined;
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
  const login = form([['token', 'Token de acesso', 'password']], 'Entrar', async data => {
    profile = await api('session', 'POST', undefined, { Authorization: 'Bearer ' + data.token.trim() });
    landing();
  });
  login.className = 'card';
  content.append(login);
  box.append(art, content);
  screen.replaceChildren(box);
}

async function restore() {
  try {
    profile = await api('me');
    landing();
  } catch (error) {
    signIn();
    if (error.status !== 401) message(error.message);
  }
}

function landing() {
  if (profile.role === 'admin') vaults();
  else catalog();
}

function layout(id, ...content) {
  section = id;
  document.body.dataset.mode = profile.role;
  const entries = profile.role === 'admin' ? [
    ['vaults', 'Cofres', '▤', vaults], ['members', 'Colaboradores', '◎', members], ['sectors', 'Setores', '◫', sectors]
  ] : [
    ['secrets', 'Credenciais', '▤', catalog], ['integration', 'Integração', '›_', integration]
  ];
  const active = entries.find(([key]) => key === section);
  locationLabel.textContent = (profile.role === 'admin' ? 'Administração' : 'Área do colaborador') + ' / ' + active[1];
  accessLabel.textContent = profile.role === 'admin' ? 'Acesso administrativo' : 'Acesso individual';
  const account = el('div', undefined, 'account');
  const accountText = el('div');
  accountText.append(el('div', profile.label));
  if (profile.sectors?.length) accountText.append(el('p', profile.sectors.join(', ')));
  account.append(el('span', Array.from(profile.label)[0]?.toUpperCase() || 'S', 'initial'), accountText);
  identity.replaceChildren(account, button('Sair', async () => {
    await api('session', 'DELETE');
    signIn();
  }, 'quiet'));
  nav.replaceChildren(...entries.map(([key, label, icon, show]) => {
    const link = button('', show, 'quiet');
    const glyph = el('span', icon, 'nav-icon');
    glyph.setAttribute('aria-hidden', 'true');
    link.append(glyph, document.createTextNode(label));
    if (key === section) link.setAttribute('aria-current', 'page');
    return link;
  }));
  screen.replaceChildren(...content);
}

function pageList(path, title, placeholder, renderItem, empty = 'Nenhum resultado.', style = 'inventory', state = {}) {
  const limit = 20;
  let offset = state.offset || 0;
  let version = 0;
  let timer;
  const root = el('section', undefined, 'page-list');
  const toolbar = el('div', undefined, 'section-head');
  const search = el('input', undefined, 'search');
  search.type = 'search';
  search.placeholder = placeholder;
  search.value = state.query || '';
  search.setAttribute('aria-label', placeholder);
  toolbar.append(el('h2', title), search);
  const list = el('div', undefined, style);
  const status = el('p', undefined, 'list-status');
  status.setAttribute('role', 'status');
  const pager = el('div', undefined, 'pager');
  const indicator = el('span');
  const previous = el('button', 'Anterior', 'quiet');
  const next = el('button', 'Próxima', 'quiet');
  previous.type = next.type = 'button';
  previous.onclick = () => { offset = Math.max(0, offset - limit); refresh(); };
  next.onclick = () => { offset += limit; refresh(); };
  pager.append(previous, indicator, next);
  root.append(toolbar, list, status, pager);

  async function refresh() {
    const current = ++version;
    state.offset = offset;
    state.query = search.value;
    const query = new URLSearchParams({ q: search.value.trim(), offset, limit });
    list.setAttribute('aria-busy', 'true');
    previous.disabled = next.disabled = true;
    try {
      const data = await api(path + (path.includes('?') ? '&' : '?') + query);
      if (current !== version) return;
      if (!data.items.length && offset > 0) {
        offset -= limit;
        return refresh();
      }
      list.replaceChildren(...data.items.map(renderItem));
      status.textContent = data.items.length ? '' : search.value ? 'Nenhum resultado para a busca.' : empty;
      indicator.textContent = `Página ${offset / limit + 1}`;
      pager.hidden = offset === 0 && !data.more;
      previous.disabled = offset === 0;
      next.disabled = !data.more;
    } catch (error) {
      if (current === version) status.textContent = error.message;
    } finally {
      if (current === version) list.removeAttribute('aria-busy');
    }
  }
  search.oninput = () => {
    state.offset = offset = 0;
    state.query = search.value;
    version++;
    clearTimeout(timer);
    timer = setTimeout(refresh, 220);
  };
  pager.hidden = true;
  status.textContent = 'Carregando…';
  refresh();
  return { root, refresh };
}

function countLabel(number, singular, plural) {
  return number + ' ' + (number === 1 ? singular : plural);
}

async function copy(value) {
  await navigator.clipboard.writeText(value);
  message('Copiado para a área de transferência.');
}

function showValue(title, value, explanation) {
  const content = el('div', undefined, 'stack');
  if (explanation) content.append(el('p', explanation));
  const feedback = el('p');
  feedback.setAttribute('role', 'status');
  content.append(el('pre', value), button('Copiar', async () => {
    try {
      await navigator.clipboard.writeText(value);
      feedback.textContent = 'Copiado.';
    } catch {
      feedback.textContent = 'Selecione o valor para copiá-lo manualmente.';
    }
  }, 'primary'), feedback);
  open(title, content);
}

function save(path, body, refresh, create = false) {
  return api('admin/' + path, 'PUT', body, create ? { 'If-None-Match': '*' } : {}).then(async () => {
    dialog.close();
    await refresh();
  });
}

async function remove(path, question, refresh) {
  if (!confirm(question)) return;
  await api('admin/' + path, 'DELETE');
  await refresh();
}

function back(label, action) {
  const root = el('div', undefined, 'breadcrumb');
  root.append(button('‹ ' + label, action, 'quiet'));
  return root;
}

function vaults() {
  const list = pageList('admin/browse/vaults', 'Cofres cadastrados', 'Buscar cofres', vault =>
    row(vault.id, vault.description, [button('Abrir cofre', () => credentials(vault), 'primary')],
      [[countLabel(vault.credential_count, 'credencial', 'credenciais')]]), 'Crie um cofre para começar.');
  layout('vaults', header('Cofres', 'Escolha onde guardar e publicar as credenciais da equipe.',
    button('Novo cofre', () => editVault(null, list.refresh), 'primary')), list.root);
}

function editVault(vault, refresh) {
  open(vault ? 'Editar cofre' : 'Novo cofre', form([
    ...(!vault ? [['id', 'Identificador do cofre', 'text', '', { example: 'financeiro', usage: 'Nome único do cofre usado na API e na CLI. Fica fixo após salvar.' }]] : []),
    ['description', 'Descrição', 'textarea', vault?.description]
  ], 'Salvar cofre', async data => {
    const id = vault?.id || data.id;
    await save('vaults/' + id, { description: data.description }, vault ? () => credentials({ id, description: data.description }) : refresh, !vault);
  }));
}

function credentials(vault) {
  const selected = new Set();
  const tools = el('div', undefined, 'batch-actions');
  const count = el('span', undefined, 'batch-count');
  count.setAttribute('role', 'status');

  let publishing = false;
  function updateSelection() {
    count.textContent = countLabel(selected.size, 'rascunho selecionado', 'rascunhos selecionados');
    publishSelected.disabled = publishing || selected.size === 0;
    publishAll.disabled = publishing;
  }

  async function publish(body, question) {
    if (publishing || !confirm(question + ' As credenciais ficarão disponíveis para os colaboradores com permissão.')) return;
    publishing = true;
    message();
    updateSelection();
    try {
      const result = await api('admin/vaults/' + vault.id + '/publish', 'POST', body);
      selected.clear();
      await list.refresh();
      message(result.published ? countLabel(result.published, 'credencial publicada', 'credenciais publicadas') + '.' : 'Nenhum rascunho para publicar.');
    } catch (error) {
      message(error.message);
    } finally {
      publishing = false;
      updateSelection();
    }
  }

  const publishSelected = el('button', 'Publicar selecionados');
  publishSelected.type = 'button';
  publishSelected.onclick = () => publish({ names: [...selected] }, 'Publicar ' + countLabel(selected.size, 'rascunho', 'rascunhos') + ' de ' + vault.id + '?');
  const publishAll = el('button', 'Publicar todos os rascunhos', 'quiet');
  publishAll.type = 'button';
  publishAll.onclick = () => publish({ all: true }, 'Publicar todos os rascunhos de ' + vault.id + ', incluindo os de outras páginas?');
  tools.append(count, publishSelected, publishAll);
  updateSelection();

  const list = pageList('admin/browse/credentials?vault=' + encodeURIComponent(vault.id), 'Credenciais', 'Buscar neste cofre', entry => {
    const item = row(entry.name, entry.kind, [button('Gerenciar', () => adminCredential(vault, entry), 'primary')],
      [[countLabel(entry.field_count, 'campo', 'campos')], [entry.published ? 'Publicada' : 'Rascunho', entry.published]], 'row resource batch-row');
    const checkbox = el('input', undefined, 'batch-checkbox');
    checkbox.type = 'checkbox';
    checkbox.setAttribute('aria-label', 'Selecionar ' + entry.name);
    checkbox.checked = selected.has(entry.name) && !entry.published;
    checkbox.disabled = entry.published;
    checkbox.onchange = () => {
      if (publishing) {
        checkbox.checked = selected.has(entry.name);
        return;
      }
      if (checkbox.checked && selected.size >= 1000) {
        checkbox.checked = false;
        message('Selecione até 1000 rascunhos por vez.');
      } else if (checkbox.checked) selected.add(entry.name);
      else selected.delete(entry.name);
      updateSelection();
    };
    item.prepend(checkbox);
    return item;
  }, 'Nenhuma credencial neste cofre.');
  const controls = el('div', undefined, 'actions');
  controls.append(button('Editar cofre', () => editVault(vault, list.refresh)), button('Excluir cofre vazio',
    () => remove('vaults/' + vault.id, 'Excluir este cofre vazio?', vaults), 'quiet danger'));
  const breadcrumb = back('Todos os cofres', vaults);
  breadcrumb.append(controls);
  layout('vaults', breadcrumb, detailHeader(vault.id, vault.description,
    button('Nova credencial', () => newCredential(vault), 'primary')), tools, list.root);
}

function newCredential(vault) {
  const editor = form([
    ['id', 'Identificador da credencial', 'text', '', { example: 'api-pagamentos', usage: 'Nome único dentro de ' + vault.id + ' usado na API e na CLI. Fica fixo após salvar.' }],
    ['kind', 'Tipo', 'text', 'login', { example: 'api-key', usage: 'Etiqueta para classificar a credencial, como login ou api-key.' }],
    ['field', 'Nome do primeiro campo', 'text', 'username', { example: 'client_id', usage: 'Nome usado com ?field=client_id na API ou --field client_id na CLI.' }],
    ['value', 'Valor', 'textarea']
  ], 'Criar credencial', async data => {
    let fields;
    if (data.entry_mode === 'json') {
      try { fields = JSON.parse(data.json); }
      catch { throw new Error('Informe um objeto JSON válido.'); }
      if (!fields || Array.isArray(fields) || typeof fields !== 'object' || Object.values(fields).some(value => typeof value !== 'string')) {
        throw new Error('O JSON deve ser um objeto com nomes de campos e valores de texto.');
      }
    } else {
      fields = { [data.field]: data.value };
    }
    await save(`secrets/${vault.id}/${data.id}`, { kind: data.kind, fields },
      () => adminCredential(vault, { name: data.id, kind: data.kind, published: false }), true);
  });
  const mode = el('select');
  const modeLabel = el('label', 'Como adicionar campos');
  mode.name = 'entry_mode';
  mode.setAttribute('aria-label', 'Como adicionar campos');
  mode.add(new Option('Começar com um campo', 'single'));
  mode.add(new Option('Importar campos em JSON', 'json'));
  modeLabel.append(mode);
  const json = el('textarea');
  const jsonLabel = el('label', 'Campos em JSON');
  json.name = 'json';
  json.placeholder = '{"username":"mateus","senha":"…","url":"https://exemplo.com"}';
  jsonLabel.append(json);
  json.disabled = jsonLabel.hidden = true;
  editor.insertBefore(modeLabel, editor.elements.field.closest('.form-field'));
  editor.insertBefore(jsonLabel, editor.lastElementChild.previousElementSibling);
  mode.onchange = () => {
    const bulk = mode.value === 'json';
    json.disabled = jsonLabel.hidden = !bulk;
    json.required = bulk;
    for (const input of [editor.elements.field, editor.elements.value]) {
      input.disabled = input.closest('.form-field').hidden = bulk;
    }
  };
  open('Nova credencial', editor);
}

function adminCredential(vault, entry) {
  const path = `secrets/${vault.id}/${entry.name}`;
  const list = pageList('admin/' + path + '/fields', 'Campos da credencial', 'Buscar campos', field =>
    row(field, '', [
      button('Atualizar valor', () => fieldEditor(path, field, list.refresh)),
      button('Remover', () => remove(path + '/fields/' + field, 'Remover o campo ' + field + '?', list.refresh), 'quiet danger')
    ], [], 'row resource'));
  const controls = el('div', undefined, 'actions');
  controls.append(
    button(entry.published ? 'Despublicar' : 'Publicar', async () => {
      await api('admin/' + path, 'PATCH', { published: !entry.published });
      adminCredential(vault, { ...entry, published: !entry.published });
    }),
    button('Editar tipo', () => open('Editar tipo', form([
      ['kind', 'Tipo', 'text', entry.kind, { example: 'api-key', usage: 'Etiqueta usada para classificar a credencial.' }]
    ], 'Salvar tipo', async data => {
      await api('admin/' + path, 'PATCH', { kind: data.kind });
      dialog.close();
      adminCredential(vault, { ...entry, kind: data.kind });
    }))),
    button('Excluir credencial', () => remove(path, 'Excluir a credencial e suas permissões?', () => credentials(vault)), 'quiet danger')
  );
  const breadcrumb = back(vault.id, () => credentials(vault));
  breadcrumb.append(controls);
  layout('vaults', breadcrumb, detailHeader(entry.name, entry.kind + ' · ' + (entry.published ? 'Publicada' : 'Rascunho'),
    button('Adicionar campo', () => fieldEditor(path, null, list.refresh), 'primary')), list.root);
}

function fieldEditor(path, field, refresh) {
  open(field ? 'Atualizar ' + field : 'Adicionar campo', form([
    ...(!field ? [['field', 'Nome do campo', 'text', '', { example: 'client_id', usage: 'Nome único nesta credencial usado para buscar o valor na API e na CLI.' }]] : []),
    ['value', 'Valor', 'textarea']
  ], 'Salvar campo', data => save(path + '/fields/' + (field || data.field), { value: data.value }, refresh, !field)));
}

function catalog() {
  const list = pageList('catalog', 'Credenciais publicadas', 'Buscar por credencial, cofre ou tipo', entry =>
    row(entry.name, entry.vault, [button('Abrir credencial', () => memberCredential(entry), 'primary')],
      [[entry.kind], [countLabel(entry.field_count, 'campo', 'campos')]], 'row resource'),
    'Nenhuma credencial foi publicada para você.', 'tiles');
  layout('secrets', header('Credenciais', 'Consulte as credenciais que você recebeu do seu setor ou diretamente.'), list.root);
}

function memberCredential(entry) {
  const path = `vaults/${entry.vault}/secrets/${entry.name}`;
  const list = pageList(path + '/fields', 'Campos', 'Buscar campos', field =>
    row(field, '', [
      button('Revelar', async () => {
        const data = await api(path + '?field=' + encodeURIComponent(field));
        showValue(field, data.value);
      }, 'primary')
    ], [], 'row resource'));
  layout('secrets', back('Todas as credenciais', catalog),
    detailHeader(entry.name, entry.vault + ' · ' + entry.kind, button('Copiar endpoint', () => copy(location.origin + '/v1/' + path))), list.root);
}

function integration() {
  const options = el('div', undefined, 'stack');
  for (const [title, description, snippet] of [
    ['PowerShell · Processo da skill', 'Define a variável para o programa iniciado e seus subprocessos.',
      '$env:SHIELD_URL = "' + location.origin + '"\nshield exec --field senha VERCEL_PASSWORD financeiro vercel -- .\\minha-skill.exe'],
    ['PowerShell · Perfil do Windows', 'Grava a variável no perfil do usuário. Reabra o terminal para carregar a atualização.',
      'shield env set --field senha VERCEL_PASSWORD financeiro vercel']
  ]) {
    const card = el('section', undefined, 'card stack');
    card.append(el('h2', title), el('p', description), el('pre', snippet), button('Copiar comando', () => copy(snippet), 'quiet'));
    options.append(card);
  }
  const setup = el('section', undefined, 'card stack');
  const download = el('a', 'Baixar a CLI para Windows');
  download.href = 'https://github.com/mateuslh/shield-vault/releases/latest';
  setup.append(el('h2', 'Instalação no Windows'), download,
    el('p', 'Rode install no arquivo baixado e abra um novo PowerShell. Depois, use shield configure para salvar seu token individual no perfil.'));
  options.prepend(setup);
  layout('integration', header('Integração com skills', 'Instale a CLI uma vez e use shield de qualquer pasta.'), options);
}

function issueToken(member, refresh) {
  const editor = form([
    ['duration', 'Validade do token', 'select', 'timed', [['timed', 'Definir duração'], ['permanent', 'Sem expiração']]],
    ['hours', 'Validade em horas', 'number', '168']
  ], 'Emitir token', async data => {
    const body = data.duration === 'permanent' ? { permanent: true } : { hours: Number(data.hours) };
    const result = await api('admin/members/' + member.id + '/token', 'POST', body);
    showValue('Token de ' + member.label, result.token, 'Copie agora e compartilhe por um canal seguro. A emissão revoga o token anterior.');
    await refresh();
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

function members() {
  const list = pageList('admin/browse/members', 'Colaboradores cadastrados', 'Buscar pessoas ou setores', member => {
    const expiry = member.expires && new Date(member.expires);
    const status = !member.has_token ? 'Sem token' : !expiry ? 'Token sem expiração' : expiry > new Date() ? 'Expira em ' + expiry.toLocaleString('pt-BR') : 'Token expirado';
    return row(member.label, member.id + ' · ' + status, [
      button('Setores e cadastro', () => editMember(member, list.refresh)),
      button('Permissões', () => permissions(member, 'member')),
      button(member.has_token ? 'Substituir token' : 'Emitir token', () => issueToken(member, list.refresh)),
      ...(member.has_token ? [button('Revogar token', () => remove('members/' + member.id + '/token', 'Revogar o token?', list.refresh))] : []),
      button('Excluir', () => remove('members/' + member.id, 'Excluir o colaborador, seu token e suas permissões?', list.refresh), 'quiet danger')
    ], [
      [member.sectors.length ? countLabel(member.sectors.length, 'setor', 'setores') : 'Sem setor'],
      [countLabel(member.direct_count, 'credencial avulsa', 'credenciais avulsas')],
      ...(member.vault_count ? [[countLabel(member.vault_count, 'cofre inteiro', 'cofres inteiros'), true]] : [])
    ]);
  }, 'Cadastre um colaborador para distribuir acessos individuais.');
  layout('members', header('Colaboradores', 'Gerencie os setores, os tokens e as permissões individuais.',
    button('Novo colaborador', () => editMember(null, list.refresh), 'primary')), list.root);
}

function editMember(member, refresh) {
  const selected = new Map((member?.sectors || []).map((id, index) => [id, member.sector_labels[index]]));
  const editor = form([
    ...(!member ? [['id', 'Identificador do colaborador', 'text', '', { example: 'mateus-silva', usage: 'Identifica a pessoa para associar tokens e permissões. O identificador fica fixo após salvar.' }]] : []),
    ['label', 'Nome', 'text', member?.label]
  ], 'Salvar colaborador', data => save('members/' + (member?.id || data.id),
    { label: data.label, sectors: [...selected.keys()] }, refresh, !member));
  const chips = el('div', undefined, 'actions selected-sectors');
  const list = pageList('admin/browse/sectors', 'Setores disponíveis', 'Buscar setores', sector => {
    const label = el('label', undefined, 'sector-choice');
    const input = el('input');
    input.type = 'checkbox';
    input.value = sector.id;
    input.checked = selected.has(sector.id);
    input.onchange = () => {
      if (input.checked) selected.set(sector.id, sector.label);
      else selected.delete(sector.id);
      showSelection();
    };
    label.append(input, el('span', sector.label));
    return label;
  }, 'Cadastre setores na área Setores.');
  function showSelection() {
    chips.replaceChildren(...[...selected].map(([id, label]) => button(label + ' ×', () => {
      selected.delete(id);
      for (const input of list.root.querySelectorAll('input[type=checkbox]')) if (input.value === id) input.checked = false;
      showSelection();
    }, 'quiet')));
    if (!selected.size) chips.append(el('p', 'Nenhum setor selecionado.'));
  }
  showSelection();
  const panel = el('fieldset', undefined, 'field-editor');
  panel.append(el('legend', 'Setores do colaborador'), chips, list.root);
  editor.insertBefore(panel, editor.lastElementChild.previousElementSibling);
  open(member ? 'Editar colaborador' : 'Novo colaborador', editor);
}

function sectors() {
  const list = pageList('admin/browse/sectors', 'Setores cadastrados', 'Buscar setores', sector =>
    row(sector.label, sector.id, [
      button('Credenciais do setor', () => permissions(sector, 'sector'), 'primary'),
      button('Editar', () => editSector(sector, list.refresh)),
      button('Excluir', () => remove('sectors/' + sector.id, 'Excluir o setor e remover seus acessos herdados?', list.refresh), 'quiet danger')
    ], [[countLabel(sector.member_count, 'colaborador', 'colaboradores')], [countLabel(sector.credential_count, 'credencial avulsa', 'credenciais avulsas')],
      ...(sector.vault_count ? [[countLabel(sector.vault_count, 'cofre inteiro', 'cofres inteiros'), true]] : [])]),
    'Crie um setor para compartilhar um conjunto de credenciais.');
  layout('sectors', header('Setores', 'Escolha as credenciais que as pessoas de cada setor podem consultar.',
    button('Novo setor', () => editSector(null, list.refresh), 'primary')), list.root);
}

function editSector(sector, refresh) {
  open(sector ? 'Editar setor' : 'Novo setor', form([
    ...(!sector ? [['id', 'Identificador do setor', 'text', '', { example: 'engenharia', usage: 'Nome técnico único do setor. Fica fixo após salvar.' }]] : []),
    ['label', 'Nome', 'text', sector?.label]
  ], 'Salvar setor', data => save('sectors/' + (sector?.id || data.id), { label: data.label }, refresh, !sector)));
}

function grantCheckbox(label, accessibleLabel, granted, inherited, change) {
  const control = el('label', undefined, 'grant-checkbox');
  const input = el('input');
  input.type = 'checkbox';
  input.setAttribute('aria-label', accessibleLabel);
  input.checked = granted;
  input.indeterminate = !granted && inherited;
  input.onchange = async () => {
    input.disabled = true;
    try {
      await change(input.checked);
    } catch (error) {
      input.checked = granted;
      input.indeterminate = !granted && inherited;
      const status = control.closest('.permissions-tree')?.querySelector('[data-grant-status]');
      if (status) status.textContent = error.message;
    } finally {
      input.disabled = false;
    }
  };
  control.append(input, el('span', label));
  return control;
}

function permissions(entity, scope) {
  const isMember = scope === 'member';
  const wholeBase = (isMember ? 'member-vault-grants/' : 'sector-vault-grants/') + entity.id + '/';
  const itemBase = (isMember ? 'grants/' : 'sector-grants/') + entity.id + '/';
  const query = 'scope=' + scope + '&id=' + encodeURIComponent(entity.id);
  const expanded = new Set();
  const childPages = new Map();
  const content = el('div', undefined, 'stack permissions-tree');
  const feedback = el('p', undefined, 'list-status');
  feedback.dataset.grantStatus = '';
  feedback.setAttribute('role', 'status');

  async function saveGrant(path, enabled, success) {
    await api('admin/' + path, enabled ? 'PUT' : 'DELETE');
    await vaultList.refresh();
    feedback.textContent = success;
  }

  function credentialList(vault) {
    if (!childPages.has(vault.id)) childPages.set(vault.id, {});
    return pageList('admin/browse/permissions?' + query + '&vault=' + encodeURIComponent(vault.id), 'Credenciais do cofre', 'Buscar em ' + vault.id, entry => {
      const toggle = grantCheckbox('Acesso direto', 'Acesso direto a ' + entry.name, entry.granted, entry.inherited || entry.via_vault, enabled =>
        saveGrant(itemBase + vault.id + '/' + entry.name, enabled, enabled ? 'Acesso direto concedido a ' + entry.name + '.' : 'Acesso direto removido de ' + entry.name + '.'));
      return row(entry.name, '', [toggle], [
        [entry.published ? 'Publicada' : 'Rascunho', entry.published],
        ...(entry.via_vault ? [['Cofre inteiro', true]] : []),
        ...(entry.inherited ? [['Herdada do setor', true]] : [])
      ], 'row resource permission-credential');
    }, 'Nenhuma credencial neste cofre.', 'inventory', childPages.get(vault.id)).root;
  }

  const vaultList = pageList('admin/browse/permission-vaults?' + query, 'Cofres', 'Buscar cofres', vault => {
    const group = el('section', undefined, 'permission-vault');
    const header = el('div', undefined, 'permission-vault-head');
    const child = el('div', undefined, 'permission-vault-items');
    child.id = 'permissions-vault-' + vault.id;
    const details = el('div', undefined, 'permission-vault-label');
    const counts = el('div', undefined, 'permission-badges');
    counts.append(el('span', countLabel(vault.credential_count, 'credencial', 'credenciais'), 'badge'));
    if (vault.selected_count) counts.append(el('span', countLabel(vault.selected_count, 'acesso direto', 'acessos diretos'), 'badge'));
    if (vault.inherited) counts.append(el('span', 'Cofre herdado do setor', 'badge live'));
    const disclosure = button('', () => {
      if (expanded.has(vault.id)) expanded.delete(vault.id);
      else expanded.add(vault.id);
      renderExpanded();
    }, 'permission-disclosure quiet');
    disclosure.setAttribute('aria-controls', child.id);
    disclosure.setAttribute('aria-label', 'Credenciais de ' + vault.id);
    const arrow = el('span', '›', 'permission-chevron');
    arrow.setAttribute('aria-hidden', 'true');
    disclosure.append(arrow, el('strong', vault.id));
    details.append(disclosure, counts);
    const toggle = grantCheckbox('Cofre inteiro', 'Cofre inteiro ' + vault.id, vault.granted, vault.inherited || vault.selected_count > 0, enabled =>
      saveGrant(wholeBase + vault.id, enabled, enabled
        ? 'Cofre inteiro liberado em ' + vault.id + '.'
        : 'Acesso ao cofre inteiro removido de ' + vault.id + '.'));
    header.append(details, toggle);
    group.append(header, child);
    function renderExpanded() {
      const open = expanded.has(vault.id);
      disclosure.setAttribute('aria-expanded', String(open));
      child.hidden = !open;
      if (open && !child.firstChild) child.append(credentialList(vault));
    }
    renderExpanded();
    return group;
  }, 'Crie um cofre para gerenciar o acesso.');

  content.append(
    el('p', 'Marque Cofre inteiro para liberar todas as credenciais publicadas agora e as publicadas no futuro. Expanda um cofre para conceder acesso a credenciais específicas.'),
    el('p', isMember
      ? 'A caixa parcial indica acesso por credenciais avulsas ou por um setor. Remover o acesso direto mantém as permissões herdadas.'
      : 'A caixa parcial indica acesso a credenciais avulsas. Remover o acesso ao cofre mantém as permissões avulsas.'),
    vaultList.root, feedback
  );
  open('Permissões de ' + entity.label, content);
}

restore();
