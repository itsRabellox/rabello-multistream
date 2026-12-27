"""Requer o simulador do pacote, Chromium e Playwright. Apenas chaves fictícias."""
import os
from pathlib import Path
from playwright.sync_api import sync_playwright
out=Path(os.getenv('SCREENSHOTS','.'))
with sync_playwright() as pw:
    browser=pw.chromium.launch(executable_path=os.getenv('CHROME','/usr/bin/chromium'),args=['--no-sandbox'])
    page=browser.new_page(viewport={'width':365,'height':588})
    page.set_default_timeout(3500)
    errors=[]
    page.on('pageerror',lambda e:errors.append(str(e)))
    page.goto('http://127.0.0.1:18376/')
    page.fill('#pin','23456789')
    page.click('#pairForm button')
    page.wait_for_selector('#dashboard:not([hidden])')
    assert page.is_visible('#demo')
    page.screenshot(path=out/'first.png')
    page.click('#manage')
    page.click('#cloud')
    page.click('#oauth')
    page.screenshot(path=out/'restream.png')
    page.click('#close')
    for name in ('TikTok','Twitch','Kick','YouTube'):
        page.click('#manage')
        page.click('[data-pick="'+name+'"]')
        assert 'Restream' not in page.inner_text('#modal')
        assert name in page.inner_text('#modalTitle')
        page.screenshot(path=out/(name+'.png'))
        page.click('#platformLogin')
        assert page.is_visible('#appSecret')==(name!='Twitch')
        if name=='TikTok':
            page.screenshot(path=out/'connect.png')
        page.fill('#appClient','client-demo')
        if name!='Twitch':
            page.fill('#appSecret','private-demo')
        page.click('#providerForm button')
        page.wait_for_selector('#saveImport')
        if name=='YouTube':
            assert page.is_disabled('#saveImport')
            page.select_option('#choices','1')
            assert 'Jogos' in page.inner_text('#fullName')
            page.screenshot(path=out/'choices.png')
        if name=='TikTok':
            assert 'URL' in page.inner_text('#importNote')
        page.click('#saveImport')
        page.wait_for_selector('dialog',state='hidden')
        if name=='TikTok':
            page.click('[data-fill]')
            page.fill('#server','rtmps://testing.invalid/live')
            page.fill('#key','dummy-key')
            page.click('#keyform button')
            page.wait_for_selector('dialog',state='hidden')
    assert page.locator('[aria-checked=true]').count()==0
    assert page.locator('[role=switch]').count()==5
    page.screenshot(path=out/'imported.png')
    page.click('[aria-label="Twitch @rabello"]')
    page.click('[aria-label="TikTok Rabello"]')
    page.click('#review')
    page.wait_for_selector('#go')
    assert page.locator('#body li').count()==2
    page.screenshot(path=out/'loginreview.png')
    page.click('#cancel')
    for i in range(4):
        page.click('[data-more^=a] >> nth=0')
        page.click('#remove')
        page.click('#yes')
        page.wait_for_selector('dialog',state='hidden')
    assert page.locator('[role=switch]').count()==1
    page.click('button[role=switch]')
    page.wait_for_selector('[aria-checked=true]')
    for name in ('TikTok','Kick','YouTube'):
        page.click('[data-add="'+name+'"]')
        page.click('#direct')
        page.fill('#label','Rabello')
        page.fill('#server','rtmps://testing.invalid/live')
        page.fill('#key','dummy-key')
        page.click('#keyform button')
        page.wait_for_selector('dialog',state='hidden')
        if name=='TikTok':
            page.click('[aria-label="TikTok Rabello"]')
            page.wait_for_selector('[aria-label="TikTok Rabello"][aria-checked=true]')
    page.reload()
    page.wait_for_selector('#review:not(:disabled)')
    page.screenshot(path=out/'panel.png')
    assert page.locator('[aria-checked=true]').count()==2
    page.click('#review')
    page.wait_for_selector('#body li')
    assert page.locator('#body li').count()==2
    page.screenshot(path=out/'review.png')
    page.click('#go')
    page.wait_for_selector('#stop:not([hidden])')
    page.wait_for_selector('small.sent')
    page.screenshot(path=out/'live.png')
    assert page.locator('small.sent').count()==2
    page.click('#stop')
    page.click('#yes')
    page.wait_for_selector('#review:not([hidden])')
    page.set_viewport_size({'width':265,'height':480})
    assert page.evaluate('document.body.scrollWidth<=innerWidth')
    page.click('#manage')
    page.click('[data-pick="TikTok"]')
    assert page.evaluate('document.querySelector("dialog").scrollWidth<=document.querySelector("dialog").clientWidth')
    page.click('#close')
    page.click('#config')
    page.select_option('#codec','1')
    page.fill('#rate','5000')
    page.click('#options button')
    page.wait_for_selector('dialog',state='hidden')
    page.click('#config')
    assert page.input_value('#rate')=='5000'
    page.click('#unpair')
    page.wait_for_selector('#pair:not([hidden])')
    assert not page.evaluate('localStorage.getItem("rabello.panel")')
    assert not errors,errors
    browser.close()
    print('OK • Pareamento, canais, persistência, revisão, envio simulado, encerramento, dock estreito e ajustes.')

