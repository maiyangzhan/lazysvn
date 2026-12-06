" Run with Vim -es or Neovim --headless. Requires svn and svnadmin.
set nomore
execute 'set runtimepath^=' . fnameescape(fnamemodify(expand('<sfile>:p'), ':h:h'))

function! s:run(argv) abort
  let l:output = system(join(map(copy(a:argv), 'shellescape(v:val)'), ' '))
  if v:shell_error
    throw printf('%s failed: %s', a:argv[0], l:output)
  endif
endfunction

function! s:wait_for(check) abort
  for l:attempt in range(100)
    if call(a:check, [])
      return 1
    endif
    if exists('*term_wait')
      for l:buffer in term_list()
        call term_wait(l:buffer, 20)
      endfor
    endif
    sleep 30m
  endfor
  return 0
endfunction

function! s:terminal_open() abort
  return exists('*popup_list') ? !empty(popup_list()) : tabpagenr('$') > 1
endfunction

function! s:assert_launch(directory, arguments) abort
  call assert_true(s:wait_for({-> filereadable($LAZYSVN_TEST_PROBE)}), 'launch the job')
  if filereadable($LAZYSVN_TEST_PROBE)
    let l:job = readfile($LAZYSVN_TEST_PROBE)
    call assert_equal(resolve(a:directory), resolve(l:job[0]), 'launch the job in the expected directory')
    call assert_equal(a:arguments, l:job[1:])
  endif
  call assert_true(s:wait_for({-> !s:terminal_open()}), 'close the terminal after success')
  call delete($LAZYSVN_TEST_PROBE)
endfunction

function! s:shows_failure() abort
  let l:output = execute('messages')
  if exists('*popup_list')
    for l:popup in popup_list()
      let l:output .= join(getbufline(winbufnr(l:popup), 1, '$'), "\n")
    endfor
  elseif &buftype ==# 'terminal'
    let l:output .= join(getline(1, '$'), "\n")
  endif
  return l:output =~# 'lazysvn smoke test startup failure'
endfunction

let s:root = tempname() . ' lazysvn'
call mkdir(s:root, 'p', 0700)
try
  let s:wc = s:root . '/working copy'
  call s:run(['svnadmin', 'create', s:root . '/repository'])
  call s:run(['svn', 'checkout', 'file://' . substitute(s:root, ' ', '%20', 'g') . '/repository', s:wc])
  call mkdir(s:wc . '/nested')
  call writefile(['example'], s:wc . '/nested/example.txt')

  let s:probe = s:root . '/probe with spaces'
  call writefile(['#!/bin/sh', 'printf "%s\n" "$PWD" "$@" > "$LAZYSVN_TEST_PROBE"'], s:probe)
  call setfperm(s:probe, 'rwx------')
  let $LAZYSVN_TEST_PROBE = s:root . '/job.txt'

  nnoremap <Leader>s :echo 'existing mapping'<CR>
  let s:existing_map = maparg('<Leader>s', 'n')
  runtime plugin/lazysvn.vim
  call assert_equal(s:existing_map, maparg('<Leader>s', 'n'), 'preserve existing <Leader>s')
  call assert_false(empty(maparg('<Plug>LazySvn', 'n')), 'provide the plug mapping')

  execute 'cd' fnameescape(s:root)
  execute 'edit' fnameescape(s:wc . '/nested/example.txt')
  let g:lazysvn_cmd = s:probe
  LazySvn
  call s:assert_launch(s:wc, [])
  call assert_equal(resolve(s:root), resolve(getcwd()), 'preserve Vim cwd')

  let g:lazysvn_cmd = '"./probe with spaces" --log-limit "3"'
  LazySvn
  call s:assert_launch(s:wc, ['--log-limit', '3'])

  execute 'cd' fnameescape(s:wc . '/nested')
  execute 'edit' fnameescape(s:root . '/outside.txt')
  let g:lazysvn_cmd = [s:probe, '--log-limit', '7']
  LazySvn
  call s:assert_launch(s:wc, ['--log-limit', '7'])
  call assert_equal(resolve(s:wc . '/nested'), resolve(getcwd()), 'preserve fallback cwd')

  execute 'cd' fnameescape(s:root)
  let g:lazysvn_cmd = [s:probe, '--cwd', 'working copy']
  LazySvn
  call s:assert_launch(s:root, ['--cwd', 'working copy'])

  execute 'cd' fnameescape(s:wc)
  let g:lazysvn_cmd = s:root . '/missing executable'
  LazySvn
  call assert_match('cannot execute g:lazysvn_cmd', execute('messages'))
  call assert_false(s:terminal_open(), 'avoid leaving an empty terminal on launch error')

  let s:broken = s:root . '/broken probe'
  call writefile(['#!/bin/sh', 'echo "lazysvn smoke test startup failure" >&2', 'exit 42'], s:broken)
  call setfperm(s:broken, 'rwx------')
  let g:lazysvn_cmd = s:broken
  LazySvn
  call assert_true(s:wait_for(function('s:shows_failure')), 'keep the startup diagnostic visible')
catch
  call add(v:errors, v:exception . ' at ' . v:throwpoint)
finally
  call delete(s:root, 'rf')
endtry

if !empty(v:errors)
  for s:error in v:errors
    echomsg s:error
  endfor
  cquit
endif
qa!
