function! lazysvn#open() abort
  try
    let l:argv = s:command()
    let l:cwd = s:working_directory(l:argv)
    let l:server = get(g:, 'lazysvn_vim_remote', 0) && has('clientserver') ? v:servername : ''
    let l:options = {'cwd': l:cwd, 'env': {'VIM_SERVERNAME': l:server}}
    if has('nvim')
      call s:open_nvim(l:argv, l:options)
    elseif exists('*term_start')
      call s:open_vim(l:argv, l:options)
    else
      throw 'this Vim build has no terminal support'
    endif
  catch
    echohl ErrorMsg
    echomsg 'lazysvn: ' . v:exception
    echohl None
  endtry
endfunction

function! s:command() abort
  if type(g:lazysvn_cmd) == v:t_list
    let l:argv = copy(g:lazysvn_cmd)
  else
    let l:command = g:lazysvn_cmd
    if !empty(l:command) && executable(l:command)
      let l:argv = [l:command]
    else
      let l:argv = s:split_command(l:command)
    endif
  endif
  if empty(l:argv) || !executable(l:argv[0])
    throw 'cannot execute g:lazysvn_cmd: ' . string(g:lazysvn_cmd)
  endif
  " Resolve paths relative to Vim's cwd before changing the job's cwd.
  if l:argv[0] =~# '/'
    let l:argv[0] = exepath(l:argv[0])
  endif
  return l:argv
endfunction

function! s:split_command(command) abort
  " Match the double quotes and backslash escapes accepted by Vim's job_start().
  let l:token_pattern = '^\%("\%([^"\\]\|\\.\)*"\|\\.\|[^"\\[:space:]]\)\+\ze\%(\s\|$\)'
  let l:remaining = trim(a:command)
  let l:argv = []
  while !empty(l:remaining)
    let l:token = matchstr(l:remaining, l:token_pattern)
    if empty(l:token)
      throw 'invalid quoting in g:lazysvn_cmd'
    endif
    call add(l:argv, substitute(l:token, '\\\(.\)\|"', '\1', 'g'))
    let l:remaining = trim(strpart(l:remaining, strlen(l:token)))
  endwhile
  return l:argv
endfunction

function! s:working_directory(argv) abort
  for l:arg in a:argv[1:]
    if l:arg ==# '--'
      break
    endif
    if l:arg =~# '^--\?cwd\%(=\|$\)'
      return getcwd()
    endif
  endfor
  if &buftype ==# '' && !empty(expand('%')) && bufname('%') !~# '^\a[[:alnum:]+.-]*://'
    let l:root = s:working_copy_root(expand('%:p:h'))
    if !empty(l:root)
      return l:root
    endif
  endif
  let l:root = s:working_copy_root(getcwd())
  if empty(l:root)
    throw 'no SVN working copy for the current file or working directory'
  endif
  return l:root
endfunction

function! s:working_copy_root(dir) abort
  let l:dir = resolve(a:dir)
  while !empty(l:dir)
    if isdirectory(l:dir . '/.svn')
      return l:dir
    endif
    let l:parent = fnamemodify(l:dir, ':h')
    if l:parent ==# l:dir
      break
    endif
    let l:dir = l:parent
  endwhile
  return ''
endfunction

function! s:open_vim(argv, options) abort
  let l:session = {'buffer': 0, 'popup': 0}
  let l:options = extend(copy(a:options), {
        \ 'exit_cb': function('s:on_exit', [l:session]),
        \ 'norestore': 1,
        \ })
  if exists('*popup_create')
    if !empty(filter(popup_list(), 'getbufvar(winbufnr(v:val), "&buftype") ==# "terminal"'))
      throw 'close the current terminal popup before opening another'
    endif
    let l:cols = max([1, &columns - 4])
    let l:rows = max([1, &lines - 4])
    let l:session.buffer = term_start(a:argv, extend(l:options, {
          \ 'hidden': 1, 'term_cols': l:cols, 'term_rows': l:rows,
          \ }))
    if l:session.buffer > 0
      let l:session.popup = popup_create(l:session.buffer, {
            \ 'minwidth': l:cols, 'minheight': l:rows, 'border': [],
            \ 'padding': [0, 0, 0, 0], 'zindex': 200,
            \ })
      return
    endif
  else
    tabnew
    let l:session.buffer = term_start(a:argv, extend(l:options, {'curwin': 1}))
    if l:session.buffer > 0
      startinsert
      return
    endif
    tabclose
  endif
  throw 'could not open a terminal for ' . a:argv[0]
endfunction

function! s:open_nvim(argv, options) abort
  tabnew
  let l:session = {'buffer': bufnr('%')}
  let l:options = extend(copy(a:options), {'on_exit': function('s:on_exit', [l:session])})
  if has('nvim-0.11')
    let l:job = jobstart(a:argv, extend(l:options, {'term': v:true}))
  else
    let l:job = termopen(a:argv, l:options)
  endif
  if l:job <= 0
    tabclose
    throw 'could not open a terminal for ' . a:argv[0]
  endif
  startinsert
endfunction

function! s:on_exit(session, job, status, ...) abort
  if a:status == 0
    call timer_start(0, function('s:close_terminal', [a:session]))
  endif
endfunction

function! s:close_terminal(session, timer) abort
  if get(a:session, 'popup', 0) > 0
    call popup_close(a:session.popup)
  endif
  if a:session.buffer > 0 && bufexists(a:session.buffer)
    execute 'silent! bwipeout! ' . a:session.buffer
  endif
endfunction
