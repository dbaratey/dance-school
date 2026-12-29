"""Black-box acceptance checks. Requires TEST_DATABASE_URL pointing at a separate test DB."""
import concurrent.futures
import datetime as dt
import http.client
import json
import os
from pathlib import Path
import re
import secrets
import socket
import subprocess
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / ".local/qa"
OUT.mkdir(exist_ok=True, parents=True)
DSN = os.environ["TEST_DATABASE_URL"]
if not re.search(r'(?:dbname=|/)[a-zA-Z0-9_]*(?:test|qa)[a-zA-Z0-9_]*(?:\?| |$)', DSN):
    raise SystemExit("Use a dedicated database with test or qa in its name")
assert __debug__, "Do not run with -O"
results, history, received = [], [], []
routes = set()
app = crm = None
key = secrets.token_hex(16)
platform_key=secrets.token_hex(32)
run = str(secrets.randbelow(10**7)).zfill(7)
mon = dt.date.today() + dt.timedelta(days=14-dt.date.today().weekday())
MON, TUE, SUN = [str(mon + dt.timedelta(days=n)) for n in (0, 1, 6)]


def check(title, ok, detail=""):
    results.append(dict(group=group, title=title, passed=bool(ok), detail=str(detail)))
    print("OK" if ok else "FAIL", title, detail, flush=True)


def eventually(test, timeout=14):
    until = time.monotonic() + timeout
    while time.monotonic() < until:
        if test():
            return True
        time.sleep(0.1)
    return False


def port():
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]


def request(method, path, body=None, cookie="", bearer="", portnum=None, headers=None):
    con = http.client.HTTPConnection("127.0.0.1", portnum or api_port, timeout=10)
    hdr = dict(headers or {})
    if cookie:
        hdr["Cookie"] = cookie
    if bearer:
        hdr["Authorization"] = "Bearer " + bearer
    if isinstance(body, dict):
        body = json.dumps(body).encode()
        hdr["Content-Type"] = "application/json"
    try:
        con.request(method, path, body, hdr)
        response = con.getresponse()
        raw = response.read()
        return response.status, json.loads(raw) if raw else {}, response.getheader("Set-Cookie", "")
    finally:
        con.close()


def api(method, path, payload=None, user="", token="", want=200):
    route = re.sub(r"/businesses/[^/?]+", "/businesses/{biz}", path.split("?")[0])
    route = re.sub(r"/rooms/[^/]+", "/rooms/{room}", route)
    route = re.sub(r"/bookings/[^/]+", "/bookings/{id}", route)
    route = re.sub(r"/webhooks/[^/]+", "/webhooks/{biz}", route)
    route = re.sub(r"/hooks/[^/]+", "/hooks/{hook}", route)
    route = re.sub(r"/deliveries/[^/]+", "/deliveries/{delivery}", route)
    route = re.sub(r"/payments/[^/]+/void", "/payments/{payment}/void", route)
    routes.add(method+" "+route)
    code, data, cookie = request(method, "/api"+path, payload, user, token)
    if want is not None and code != want:
        raise AssertionError((method, route, want, code, data.get("error","") if isinstance(data,dict) else ""))
    return data, cookie, code


def get(path, user=""):
    return api("GET", path, user=user)[0]


def post(path, body, user=""):
    return api("POST", path, body, user)[0]


def status(method, path, body=None, user="", token=""):
    return api(method, path, body, user, token, None)[2]


def login(number):
    cookie = api("POST", "/login", {"phone": number, "code": "0000"})[1]
    return cookie.split(";")[0], cookie


def only(rows, uid):
    return next(b for b in rows if b["id"] == uid)


class Receiver(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def do_POST(self):
        raw = self.rfile.read(int(self.headers["Content-Length"]))
        env = json.loads(raw)
        ident = env["eventId"]
        valid = (self.path == "/events" and self.headers.get("Authorization") == "Bearer "+key
                 and self.headers.get("Idempotency-Key") == ident
                 and self.headers.get("Content-Type") == "application/json")
        previous = sum(r[0] == ident for r in history)
        start = env["data"].get("start")
        history.append((ident, env, valid, time.monotonic()))
        if self.headers.get("X-Mode")=="fail":
            self.send_response(503)
            self.end_headers()
            self.wfile.write(b"retry later")
            return
        if self.headers.get("X-Mode")=="redirect":
            self.send_response(302)
            self.send_header("Location","/events")
            self.end_headers()
            return
        if self.headers.get("X-Secret"):
            self.send_response(200)
            self.end_headers()
            self.wfile.write(("accepted "+self.headers["X-Secret"]).encode())
            return
        if start == 900 and env["type"]=="booking.created" and not previous:
            self.send_response(503)
        elif start == 960 and not previous:
            # Receiver committed the operation but the acknowledgement is delayed.
            received.append(ident)
            time.sleep(5)
            return
        else:
            if ident not in received:
                received.append(ident)
            self.send_response(204)
        self.end_headers()


def stop(proc):
    if proc and proc.poll() is None:
        proc.terminate()
        proc.wait(timeout=10)


def start_app():
    global app
    env = dict(os.environ, PLATFORM_ADMIN_KEY=platform_key, ADDR=f"127.0.0.1:{api_port}", DATABASE_URL=DSN, DEMO="0",
               CRM_URL=f"http://127.0.0.1:{receiver.server_port}/events", CRM_KEY=key)
    app = subprocess.Popen([OUT/"takt"], env=env, cwd=OUT, stdout=log, stderr=log)
    def ready():
        assert app.poll() is None, "Application stopped"
        try:
            return request("GET", "/api/me")[0] == 200
        except OSError:
            return False
    assert eventually(ready)


def main():
    global group, crm
    group = "Вход и сессия"
    start_app()
    a, b, c, other = ["+700"+run+str(i) for i in range(1,5)]
    check("Гостевая сессия", get("/me")["phone"] == "")
    check("Неверный код", status("POST","/login",dict(phone=a,code="1234")) == 400)
    check("Неверный телефон", status("POST","/login",dict(phone="123",code="0000")) == 400)
    owner, cookie = login("8"+a[2:])
    owner2, _ = login(b)
    client, _ = login(c)
    stranger, _ = login(other)
    check("Нормализация номера и тестовый вход", get("/me", owner)["phone"] == a)
    check("Сессия на 30 дней и HttpOnly", all(k in cookie for k in ["HttpOnly","SameSite=Lax","Max-Age=2592000"]))
    check("Доступ гостя к кабинету отклонён", status("GET","/mine")==401)
    check("Гость не создаёт компанию", status("POST","/businesses",dict(name="A"))==401)
    check("Пустое название отклонено", status("POST","/businesses",dict(name="   "), owner)==400)
    group = "Компании и залы"
    def company(who, name):
        return post("/businesses",dict(name=name),who)["id"]
    x, y, z = company(owner,"А"), company(owner2,"Б"), company(owner,"В")
    bx, by = "/businesses/"+x, "/businesses/"+y
    check("Уникальные адреса и две компании у владельца", len({x,y,z})==3 and
          {v["id"] for v in get("/me",owner)["businesses"]}=={x,z})
    group="Настройки бизнеса"
    def profile(who="",path=bx):
        return get(path+"?date="+MON,who)
    form=dict(name="  Студия   танца ",address="Москва,  ул. Садовая, 1",contactPhone="8 (999) 123-45-67",profileVersion=1)
    original=profile()
    check("Контакты изначально пусты, номер входа скрыт",original["contactPhone"]==original["address"]=="" and a not in json.dumps(original))
    check("Гостю запрещено менять настройки",status("PUT",bx,form)==401)
    check("Владелец другой студии не может менять данные",status("PUT",bx,form,owner2)==403)
    check("Название обязательно",status("PUT",bx,dict(form,name="  "),owner)==400)
    check("Невалидный телефон отклонён",status("PUT",bx,dict(form,contactPhone="123"),owner)==400)
    check("Адрес длиннее 300 символов отклонён",status("PUT",bx,dict(form,address="я"*301),owner)==400)
    check("Нельзя перезаписать владельца",status("PUT",bx,dict(form,owner=other),owner)==400)
    check("Владелец сохранил данные без залов",status("PUT",bx,form,owner)==200 and profile(owner)["profileVersion"]==2)
    visible=profile()
    check("Публичная страница показывает название, адрес и телефон",visible["name"]=="Студия танца" and visible["address"]=="Москва, ул. Садовая, 1" and visible["contactPhone"]=="+79991234567")
    check("Телефон входа и ключ скрыты от клиентов",a not in json.dumps(visible) and not {"owner","secret","profileVersion"} & visible.keys() and get("/me",owner)["phone"]==a)
    check("Переименование отражено в списке компаний и ссылка сохранена",only(get("/me",owner)["businesses"],x)["name"]==visible["name"] and visible["id"]==x)
    check("Другие компании не изменились",profile(path=by)["name"]=="Б" and profile(path="/businesses/"+z)["contactPhone"]=="")
    check("Параллельное редактирование не затирает изменения",status("PUT",bx,dict(form,name="Старая версия"),owner)==409 and profile()==visible)
    group="Роли платформы"
    registry="/platform/businesses"
    check("Роли бизнеса, клиента и гостя разделены",[get("/me",u)["role"] for u in (owner,client,"")]==["business_admin","client","guest"])
    check("Гость, клиент и бизнес не видят реестр",all(status("GET",registry,user=u)==401 for u in ("",owner,client)))
    check("Подмена роли через телефон запрещена",status("POST","/login",dict(phone=a,code="0000",role="platform_admin"))==400)
    check("Тестовый код не открывает платформу",status("POST","/platform/login",{"key":"0000"},owner)==401 and get("/platform/me",owner)["role"]=="guest")
    data,header,_=api("POST","/platform/login",{"key":platform_key},owner)
    platform=header.split(";")[0]
    both=owner+"; "+platform
    check("Отдельная сессия платформы на 8 часов",data["role"]=="platform_admin" and all(v in header for v in ("Path=/api/platform","HttpOnly","SameSite=Strict","Max-Age=28800")))
    check("Сессии работают независимо",get("/platform/me",both)["role"]=="platform_admin" and get("/me",both)["phone"]==a and get("/me",platform)["phone"]=="")
    check("Замена имени cookie не повышает права",status("GET",registry,user=owner.replace("takt_session","takt_platform"))==401)
    check("Платформа не может менять студию и читать ключи",status("PUT",bx,form,platform)==401 and status("GET",bx+"/integration",user=platform)==403)
    check("Платформа не получает кабинет клиента",status("GET","/mine",user=platform)==401)
    admin_number="+700"+run+"5"
    start_form=dict(name="Новая студия",phone=admin_number)
    check("Бизнес не может назначить администратора через платформу",status("POST",registry,start_form,owner)==401)
    check("Некорректный номер администратора отклонён",status("POST",registry,dict(start_form,phone="123"),platform)==400)
    new_id=post(registry,start_form,platform)["id"]
    assigned,_=login(admin_number)
    check("Новая студия доступна назначенному администратору",get("/me",assigned)["businesses"]==[dict(id=new_id,name=start_form["name"])] and get("/me",platform)["businesses"]==[])
    catalog=get(registry,platform)
    check("Реестр включает разные компании без закрытых данных",all(only(catalog["businesses"],uid) for uid in (x,y,z,new_id)) and not any(k in json.dumps(catalog) for k in (admin_number,a,"secret","owner_phone")))
    check("Неверный месяц расчёта отклонён",status("GET",registry+"?month=2026-13",user=platform)==400)
    group="Настройки вебхуков"
    secret_value='qa-auth-'+secrets.token_hex(8)
    config=dict(name="Первый",url=f"http://127.0.0.1:{receiver.server_port}/events",
        events=["booking.created","booking.updated","booking.cancelled"],
        headers={"Authorization":"Bearer "+key},enabled=True,delay=2,retries=5)
    path_hooks=bx+"/hooks"
    check("Новая компания без скрытых получателей",get(bx+"/integration",owner)["hooks"]==[])
    check("Создание вебхука чужой компании запрещено", status("POST",path_hooks,config,owner2)==403)
    primary=post(path_hooks,config,owner)["id"]
    post(by+"/hooks",config,owner2)
    for label,bad in [("Выход за лимит повторов",dict(retries=11)),("Пустой список событий",dict(events=[])),
        ("Неизвестный тип события",dict(events=["bad"])),("Задержка 0 секунд",dict(delay=0)),
        ("Служебный заголовок",dict(headers={"Idempotency-Key":"1"})),("Перенос строки в заголовке",dict(headers={"X-A":"a\rb"})),
        ("Частная сеть",dict(url="https://127.0.0.1/")),("Внешний HTTP",dict(url="http://example.org/hook"))]:
        check(label+" отклонено", status("POST",path_hooks,dict(config,**bad),owner)==400)
    group="Компании и залы"
    hours = [dict(start=480,end=1380)]*6+[dict(start=0,end=0)]
    room = dict(name="Малый",area=50,rate=1000,color=0,week=hours,rules=[])
    rooms = bx+"/rooms"
    group="Обновление календаря"
    def request_unknown_stream():
        con=http.client.HTTPConnection("127.0.0.1",api_port,timeout=4)
        try:
            con.request("GET","/api/businesses/unknown/changes")
            return con.getresponse().status
        finally:
            con.close()
    check("Поток отсутствующей компании недоступен",request_unknown_stream()==404)
    conn=http.client.HTTPConnection("127.0.0.1",api_port,timeout=4)
    conn.request("GET","/api"+bx+"/changes")
    feed=conn.getresponse()
    routes.add("GET /businesses/{biz}/changes")
    def frame():
        lines=[]
        while True:
            line=feed.readline()
            if line==b"\n": return lines
            assert line
            lines.append(line.strip())
    check("Подключение без данных клиентов",feed.status==200 and feed.getheader("Content-Type")=="text/event-stream" and frame()==[b"retry: 2000",b"data: refresh"])
    rx = post(rooms,room,owner)["id"]
    check("Сигнал после сохранения зала",frame()==[b"data: refresh"])
    feed.close()
    conn.close()
    group="Компании и залы"
    ry = post(by+"/rooms",room,owner2)["id"]
    r2 = post(rooms,dict(room,name="Полночь",rate=2001,week=[dict(start=0,end=1440)]*7),owner)["id"]
    def calendar(user=owner, path=bx, extra=""):
        return get(path+"?date="+MON+extra,user)
    check("Два зала с независимыми ставками", [r["rate"] for r in calendar()["rooms"]]==[1000,2001])
    check("Создание зала чужой компании запрещено", status("POST",rooms,room,owner2)==403)
    check("Изменение чужого зала запрещено", status("PUT",rooms+"/"+rx,room,owner2)==403)
    check("Рабочая неделя из шести дней отклонена",status("POST",rooms,dict(room,week=hours[:6]),owner)==400)
    check("Нулевой тариф отклонён",status("POST",rooms,dict(room,rate=0),owner)==400)
    check("Обратный интервал отклонён",status("POST",rooms,dict(room,week=[dict(start=900,end=600)]*7),owner)==400)
    rules=[dict(mask=1,start=1080,end=1320,min=30,rate=1500),
           dict(mask=1,start=1080,end=1320,min=120,rate=1200)]
    edited=dict(room,name="Лофт",rules=rules)
    api("PUT",rooms+"/"+rx,edited,owner)
    check("Изменения зала, графика и правил сохранены",only(calendar()["rooms"],rx)==dict(edited,id=rx))
    check("Некорректная маска дней отклонена",status("PUT",rooms+"/"+rx,dict(room,rules=[dict(rules[0],mask=128)]),owner)==400)
    group = "Расписание и цена"
    def slot(start=600,end=660,r=rx,date=MON):
        return dict(start=start,end=end,room=r,date=date)
    for name,args,amount in [
        ("Базовая цена",slot(),100000),
        ("Граница двух тарифов",slot(1050,1140),200000),
        ("Скидка за длительность от двух часов",slot(1050,1170),230000),
        ("Другой день недели",slot(1050,1140,date=TUE),150000),
        ("Точное окончание в 24:00 и копейки",slot(1410,1440,r2),100050),
        ("Начало в 00:00",slot(0,30,r2),100050),
    ]:
        n=post(bx+"/quote",args)["amount"]
        check(name,n==amount,f"{n/100:g} ₽")
    for title,args in [("Выходной",slot(date=SUN)),("До открытия",slot(450,510)),
                       ("После закрытия",slot(1350,1410)),("Шаг 15 минут",slot(615,660)),
                       ("Нулевая длительность",slot(630,630)),("Невозможная дата",slot(date="2031-02-29"))]:
        check(title+" отклонено",status("POST",bx+"/quote",args)==400)
    check("Слот из чужого бизнеса отклонён",status("POST",bx+"/quote",slot(r=ry))==404)
    check("Цена в публичном календаре совпадает с расчётом",calendar("","/businesses/"+x,"&duration=90")["rooms"][0]["prices"]["1050"]==200000)
    group = "Брони и права"
    bookings=bx+"/bookings"
    def booking(*args,**kw):
        return dict(slot(*args,**kw),name="Аня",phone=other)
    def entries():
        return calendar()["bookings"]
    def mine():
        return get("/mine",client)
    check("Создание через закрытый API требует входа",status("POST",bookings,booking())==401)
    check("Чужой номер через режим администратора запрещён",status("POST",bookings,dict(booking(),admin=True),client)==403)
    check("Прошедшая дата отклонена",status("POST",bookings,booking(date="2020-01-06"),client)==400)
    check("Старая цена отклонена",status("POST",bookings,dict(booking(),expectedAmount=10),client)==400)
    first=post(bookings,booking(),client)["id"]
    check("Номер клиента берётся из сессии",only(entries(),first)["phone"]==c and get("/mine",stranger)==[])
    check("Скрытие личных данных в публичном режиме",all(calendar(u,bx,"&view=public")["bookings"]==[slot()] for u in ("",owner,owner2)))
    check("Другой владелец видит только занятый интервал",calendar(owner2)["bookings"]==[slot()])
    check("Пересечение и полное вложение отклонены",all(status("POST",bookings,args,client)==409 for args in [booking(570,630),booking(630,660),booking(570,690)]))
    second=post(bookings,dict(booking(660,720),admin=True,phone=c),owner)["id"]
    third=post(bookings,booking(r=r2),client)["id"]
    other_biz=post(by+"/bookings",booking(r=ry),client)["id"]
    check("Смежные брони и одновременная аренда разных залов",len(entries())==3)
    check("Личный кабинет в двух компаниях",{s["id"] for s in mine()}=={first,second,third,other_biz})
    url=bookings+"/"+first
    def patch(data, who=owner,path=url):
        return status("PATCH",path,data,who)
    cancel=dict(version=1,status="cancelled")
    check("Клиент не меняет оплату",patch(dict(version=1,status="paid"),client)==403)
    check("Чужая отмена запрещена",patch(cancel,stranger)==403)
    check("Перенос между компаниями запрещён",patch(dict(slot(r=ry),version=1))==404)
    check("При конфликте переноса исходная бронь сохранена",patch(dict(slot(630,690),version=1))==409 and only(entries(),first)["start"]==600)
    check("Перенос на другую дату с пересчётом",patch(dict(slot(1050,1140,date=TUE),version=1))==200 and only(mine(),first)["amount"]==150000 and only(mine(),first)["version"]==2)
    check("Неделя включает перенесённую бронь",only(calendar(owner,bx,"&days=7")["bookings"],first)["date"]==TUE)
    check("Защита от устаревшей версии",patch(cancel)==409)
    check("Самостоятельная отмена",patch(dict(cancel,version=2),client)==200 and only(mine(),first)["status"]=="cancelled")
    check("Отменённая бронь не возвращается сменой статуса",patch(dict(status="paid",version=3))==409)
    check("Освободившийся интервал можно занять повторно",status("POST",bookings,booking(1050,1140,date=TUE),client)==200)
    check("Отмена администратором",patch(cancel,owner,bookings+"/"+second)==200)
    def parallel_calls(call,count=12):
        with concurrent.futures.ThreadPoolExecutor(count) as pool:
            gate=threading.Barrier(count)
            def task(_):
                gate.wait(timeout=5)
                return call()
            return list(pool.map(task,range(count)))
    codes=parallel_calls(lambda:status("POST",bookings,booking(750,810),client))
    check("Конкуренция за один зал",codes.count(200)==1 and codes.count(409)==11, str({n:codes.count(n) for n in set(codes)}))
    group="Входящие webhooks"
    def info():
        return get(bx+"/integration",owner)
    def events(uid):
        return [v for v in info()["events"] if v["data"].get("bookingId")==uid]
    check("Журнал и ключ доступны только владельцу",all(status("GET",bx+"/integration",user=u)==403 for u in ("",client,owner2)))
    token=info()["key"]
    token2=get(by+"/integration",owner2)["key"]
    endpoint="/webhooks/"+x
    paid=dict(eventId="crm-1",bookingId=third,status="paid",version=1)
    def hook(event,secret=token):
        return status("POST",endpoint,event,token=secret)
    check("Без ключа и с ключом другой компании отказ",hook(paid,"")==403 and hook(paid,token2)==403)
    check("Чужая бронь недоступна с верным ключом",hook(dict(paid,bookingId=other_biz))==404)
    check("Пустой идентификатор события отклонён",hook(dict(paid,eventId=""))==400)
    check("Некорректный статус отклонён",hook(dict(paid,status="unknown"))==400)
    check("Устаревшая версия отклонена",hook(dict(paid,version=5))==409)
    dup=parallel_calls(lambda:hook(paid))
    check("12 одновременных повторов одного события",dup==[200]*12 and len(events(third))==2 and only(entries(),third)["version"]==2)
    check("Оплата отражена у клиента и администратора",only(mine(),third)["status"]==only(entries(),third)["status"]=="paid")
    check("Повтор ID с другим содержимым отклонён",hook(dict(paid,status="confirmed"))==409)
    check("Повтор того же статуса без новой операции",hook(dict(paid,eventId="new",version=2))==200 and len(events(third))==2)
    check("Возврат к ожиданию оплаты",hook(dict(paid,eventId="crm-2",version=2,status="confirmed"))==200 and only(mine(),third)["status"]=="confirmed")
    check("Отмена из CRM без версии",hook(dict(eventId="crm-3",bookingId=third,status="cancelled"))==200 and only(mine(),third)["status"]=="cancelled")
    check("Старое событие не восстановило отменённую бронь",hook(paid)==200 and only(mine(),third)["status"]=="cancelled" and len(events(third))==4)
    check("После отмены из CRM время доступно",status("POST",bookings,booking(r=r2),client)==200)
    check("Одинаковый ID независим для двух компаний",status("POST","/webhooks/"+y,dict(paid,bookingId=other_biz),token=token2)==200)
    group="Исходящие события"
    assert eventually(lambda:all(e["sent"] for e in info()["events"]))
    chain=[h[1] for h in history if h[1]["data"]["bookingId"]==first]
    check("Цепочка создания, переноса и отмены", [e["type"] for e in chain]==["booking.created","booking.updated","booking.cancelled"])
    check("Цена, версия и время переданы после переноса",chain[1]["data"]==dict(slot(1050,1140,date=TUE),bookingId=first,business=x,version=2,status="confirmed",amount=150000))
    check("Уведомления не содержат телефона и имени",all(not {"phone","name"}.intersection(e[1]["data"]) for e in history))
    check("Ключ, Content-Type и Idempotency-Key совпадают с контрактом",all(e[2] for e in history))
    retry=post(bookings,booking(900,930),client)["id"]
    assert patch(cancel,owner,bookings+"/"+retry)==200
    def waiting():
        es=events(retry)
        return len(es)==2 and es[1]["error"]=="HTTP 503" and not es[0]["sent"]
    check("HTTP 503 зафиксирован, отмена ждёт создания",eventually(waiting,4))
    stop(app)
    start_app()
    check("После перезапуска сессия и запись сохранены",get("/me",client)["phone"]==c and only(mine(),retry)["status"]=="cancelled")
    assert eventually(lambda:all(e["sent"] for e in events(retry)))
    h=[v for v in history if v[1]["data"]["bookingId"]==retry]
    check("После перезапуска повтор с тем же ID, затем отмена",len(h)==3 and h[0][1]==h[1][1] and h[2][1]["type"]=="booking.cancelled" and events(retry)[1]["attempts"]==2, [v[1]["type"] for v in h])
    check("Повтор входящего события после перезапуска",hook(paid)==200 and len(events(third))==4)
    timeout=post(bookings,booking(960,990),client)["id"]
    # "now()" in a DB transaction can predate an HTTP call by several seconds.
    # Measure the actual wait before redelivery instead of polling a transient error.

    assert eventually(lambda:events(timeout)[0]["sent"])
    h=[v for v in history if v[1]["data"]["bookingId"]==timeout]
    gap=h[1][3]-h[0][3]
    check("Пауза 2 с после тайм-аута 4 с",gap>=5.85,f"между началами запросов {gap:.2f} с")
    check("Два запроса при потере ответа, одна операция у получателя",len(h)==2 and h[0][1]==h[1][1] and received.count(h[0][0])==1)
    group="Имитатор CRM"
    mock_port=port()
    mock_log=OUT/"mock-check.log"
    with mock_log.open("wb") as fd:
        crm=subprocess.Popen([OUT/"crm"],env=dict(os.environ,CRM_ADDR=f"127.0.0.1:{mock_port}",CRM_KEY=key),stdout=fd,stderr=fd)
    def mock_auth():
        try:
            return request("POST","/events",chain[0],portnum=mock_port)[0]==401
        except OSError:
            return False
    check("Имитатор отклоняет запрос без ключа",eventually(mock_auth))
    def deliver(env,ident):
        return request("POST","/events",env,bearer=key,headers={"Idempotency-Key":ident},portnum=mock_port)[0]
    check("Неверный Idempotency-Key отклонён",deliver(chain[0],"bad")==400)
    check("Повтор одного конверта не дублирует запись CRM",all(deliver(e,e["eventId"])==204 for e in chain*2) and len(mock_log.read_text().splitlines())==3)
    group="Доставка по подпискам"
    def subs():
        return get(bx+"/integration",owner)["hooks"]
    def byhook(uid,failed=False):
        return get(bx+"/integration?hook="+uid+("&failed=true" if failed else ""),owner)["events"]
    secondary=dict(config,name="Второй",headers={"X-Secret":secret_value},retries=1,delay=1,events=["booking.created","booking.cancelled"])
    uid=post(path_hooks,secondary,owner)["id"]
    resource=path_hooks+"/"+uid
    check("Две независимые подписки",len(subs())==2 and len(get(by+"/integration",owner2)["hooks"])==1)
    check("Секреты не возвращаются через API",secret_value not in json.dumps(subs()) and key not in json.dumps(subs()) and only(subs(),uid)["headers"]==["X-Secret"])
    check("Чужая подписка недоступна для изменения",status("PUT",resource,dict(secondary,version=1),owner2)==403)
    check("Перенос сохранённого секрета на другой URL запрещён",status("PUT",resource,dict(secondary,version=1,url="https://example.org/new",headers={"X-Secret":""}),owner)==400)
    check("Проверка прав тестовой отправки",status("POST",resource+"/test",{"version":1},client)==403)
    before=len(entries())
    testid=post(resource+"/test",{"version":1},owner)["id"]
    def attempts(delivery,who=owner):
        return get(bx+f"/deliveries/{delivery}/attempts",who)
    assert eventually(lambda:only(byhook(uid),testid)["sent"])
    tr=only(byhook(uid),testid)
    check("Синтетическое событие только для выбранного получателя",len(entries())==before and tr["kind"]=="webhook.test" and tr["data"]=={"business":x,"test":True} and not any(ev["id"]==testid for ev in byhook(primary)))
    check("Заголовок передан, HTTP-ответ записан без секрета",attempts(testid)[0]["code"]==200 and attempts(testid)[0]["response"]=="accepted [скрыто]")
    check("Журнал попыток изолирован",status("GET",bx+f"/deliveries/{testid}/attempts",user=owner2)==403 and get(by+f"/deliveries/{testid}/attempts",owner2)==[])
    def edit(config,version):
        return status("PUT",resource,dict(config,version=version),owner)
    def test(version):
        return post(resource+"/test",dict(version=version),owner)["id"]
    preserved=dict(secondary,headers={"X-Secret":""},enabled=False)
    check("Отключение без повторного ввода секрета",edit(preserved,1)==200 and not only(subs(),uid)["enabled"])
    check("Защита настроек от устаревшей версии",edit(secondary,1)==409)
    check("Тест отключённого вебхука запрещён",status("POST",resource+"/test",{"version":2},owner)==400)
    disabled=post(bookings,booking(840,870),client)["id"]
    check("Отключённый вебхук не получает брони",len(events(disabled))==1 and events(disabled)[0]["hook"]==primary)
    check("Повторное включение без перезапуска",edit(dict(preserved,enabled=True),2)==200)
    probe2=post(bookings,booking(870,900),client)["id"]
    assert patch(dict(status="paid",version=1),owner,bookings+"/"+probe2)==200
    assert patch(dict(status="cancelled",version=2),owner,bookings+"/"+probe2)==200
    assert eventually(lambda:all(ev["sent"] for ev in events(probe2)))
    check("Разные подписки на три события",len(events(probe2))==5 and [e["kind"] for e in events(probe2) if e["hook"]==uid]==["booking.cancelled","booking.created"])
    check("Разные ID для двух получателей",len({e["eventId"] for e in events(probe2)})==5)
    check("Сохранённый заголовок передан после включения",all(attempts(e["id"])[0]["code"]==200 for e in events(probe2) if e["hook"]==uid))
    bad=dict(secondary,headers={"X-Mode":"fail"})
    assert edit(bad,3)==200
    failed=test(4)
    assert eventually(lambda:only(byhook(uid),failed)["failed"])
    tries=attempts(failed)
    check("Одна повторная попытка и остановка",len(tries)==2 and all(r["code"]==503 and r["response"]=="retry later" for r in tries))
    check("Фильтр по ошибкам", [e["id"] for e in byhook(uid,True)]==[failed])
    retry_url=bx+f"/deliveries/{failed}/retry"
    check("Чужой ручной повтор запрещён",status("POST",retry_url,{"attempts":2},owner2)==403)
    check("Повтор с устаревшим числом попыток отклонён",status("POST",retry_url,{"attempts":1},owner)==409)
    stop(app)
    start_app()
    check("Конфигурация и журнал пережили перезапуск",only(subs(),uid)["version"]==4 and len(attempts(failed))==2)
    assert edit(secondary,4)==200
    assert status("POST",retry_url,{"attempts":2},owner)==200
    assert eventually(lambda:only(byhook(uid),failed)["sent"])
    tries=attempts(failed)
    eid=only(byhook(uid),failed)["eventId"]
    check("Ручной повтор с прежним ID и новым заголовком",len(tries)==3 and tries[0]["manual"] and tries[0]["code"]==200 and len([h for h in history if h[0]==eid])==3)
    check("Успешное событие нельзя отправить повторно",status("POST",retry_url,{"attempts":3},owner)==409)
    assert edit(dict(bad,retries=0),5)==200
    terminal=test(6)
    assert eventually(lambda:only(byhook(uid),terminal)["failed"])
    check("Ноль повторов даёт единственную попытку",len(attempts(terminal))==1)
    assert edit(dict(secondary,headers={"X-Mode":"redirect"},retries=0),6)==200
    redirect=test(7)
    assert eventually(lambda:only(byhook(uid),redirect)["failed"])
    check("Редирект не выполняется",attempts(redirect)[0]["code"]==302)
    assert edit(dict(secondary,enabled=False),7)==200
    check("Ручной повтор отключённого вебхука отклонён",status("POST",bx+f"/deliveries/{terminal}/retry",{"attempts":1},owner)==409)
    check("Пагинация не возвращает более новые записи",all(r["id"]<failed for r in get(bx+f"/integration?before={failed}",owner)["events"]))
    group="Границы контракта"
    mixed=dict(slot(840,870),status="paid",version=1)
    probe=post(bookings,booking(810,840),client)["id"]
    code=patch(mixed,owner,bookings+"/"+probe)
    after=only(entries(),probe)
    check("PATCH с одновременной передачей слота и статуса отклонён",code==400,
          f"HTTP {code}, start={after['start']}, status={after['status']}")
    incomplete=booking(0,30,r2)
    del incomplete["start"]
    code=status("POST",bookings,incomplete,client)
    check("Создание без обязательного start отклонено",code==400,f"HTTP {code}, записей с 00:00: {sum(e['start']==0 for e in entries())}")
    code=status("POST",bx+"/quote",{k:v for k,v in incomplete.items() if k not in ("name","phone")})
    check("Расчёт без обязательного start отклонён",code==400,f"HTTP {code}")
    code=patch(dict(room=r2,date=TUE,end=60,version=after["version"]),owner,bookings+"/"+probe)
    after=only(mine(),probe)
    check("Перенос без обязательного start отклонён",code==400,f"HTTP {code}, start={after['start']}")
    group="Запись по публичной ссылке"
    guest_path=bx+"/guest-bookings"
    guest=dict(booking(930,990,date=TUE),phone="8"+other[2:],expectedAmount=100000)
    check("Номер гостя обязателен",status("POST",guest_path,dict(guest,phone=""))==400)
    check("Имя гостя обязательно",status("POST",guest_path,dict(guest,name="  "))==400)
    check("Нельзя передать права администратора",status("POST",guest_path,dict(guest,admin=True))==400)
    check("Чужой зал недоступен для гостевой записи",status("POST",guest_path,dict(guest,room=ry))==404)
    check("Устаревшая цена гостевой брони отклонена",status("POST",guest_path,dict(guest,expectedAmount=1))==400)
    result,headers,code=api("POST",guest_path,guest)
    check("Бронь без входа, идентификаторов и cookie",code==200 and result=={"ok":True} and not headers and get("/me")["phone"]=="")
    check("Вторая запись в то же время отклонена",status("POST",guest_path,guest)==409)
    private=get("/mine",stranger)
    item=next(b for b in private if b["date"]==TUE and b["start"]==930 and b["room"]==rx)
    guest_id=item["id"]
    check("Контактный номер нормализован, бронь видна по номеру",item["phone"]==other and item["amount"]==100000 and not any(b["id"]==guest_id for b in mine()))
    public=get(bx+"?date="+TUE+"&view=public")["bookings"]
    check("В публичном расписании только интервал",slot(930,990,date=TUE) in public)
    check("Гостевая бронь попала в журнал вебхуков",any(e["kind"]=="booking.created" for e in events(guest_id)))
    guest_url=bookings+"/"+guest_id
    check("Гость не может смотреть кабинет и отменять",status("GET","/mine")==401 and status("PATCH",guest_url,cancel)==401)
    check("Отменить может только владелец номера или администратор",status("PATCH",guest_url,cancel,client)==403 and status("PATCH",guest_url,cancel,stranger)==200)
    group="Границы контракта"
    group="Настройки бизнеса"
    check("Контакты сохранились после перезапуска",profile()["contactPhone"]=="+79991234567" and profile()["address"]==visible["address"])
    check("Очистка адреса и телефона",status("PUT",bx,dict(form,address="",contactPhone="",profileVersion=2),owner)==200 and profile()["address"]==profile()["contactPhone"]=="")
    group="Управление подпиской"
    check("Платформа сохранила сессию после перезапуска",get("/platform/me",platform)["role"]=="platform_admin")
    prefix=registry+"/"+new_id
    target="/businesses/"+new_id
    rp=post(target+"/rooms",room,assigned)["id"]
    month=MON[:7]
    def summary(m=month):
        return only(get(registry+"?month="+m,platform)["businesses"],new_id)
    def payments():
        return get(prefix+"/payments?month="+month,platform)
    first_guest=dict(booking(540,600,date=MON,r=rp),expectedAmount=100000)
    post(target+"/guest-bookings",first_guest)
    old=post(target+"/bookings",booking(660,720,date=MON,r=rp),client)["id"]
    row=summary()
    check("Учитываются залы, брони, клиенты и время",row["rooms"]==1 and row["bookings"]==2 and row["minutes"]==120 and row["clients"]==2 and row["total"]==4000 and row["due"]==0 and row["giftUsed"]==4000 and row["giftLeft"]==6000 and row["paid"]==0)
    rates=dict(version=1,month=month,base=100000,perRoom=20000,perBooking=550)
    path_rate=prefix+"/rates"
    path_pay=prefix+"/payments"
    path_pause=prefix+"/connection"
    pause=dict(version=1,suspended=True)
    pay=dict(version=3,month=month,amount=60000,note="Первая часть")
    check("Бизнес не может изменить подключение, тариф или платежи",all(status(verb,path,body,assigned)==401 for verb,path,body in [("PUT",path_pause,pause),("PUT",path_rate,rates),("POST",path_pay,pay),("GET",path_pay+"?month="+month,None)]))
    check("Отрицательная ставка запрещена",status("PUT",path_rate,dict(rates,base=-1),platform)==400)
    check("Приостановка подключения",status("PUT",path_pause,pause,platform)==200 and get(target+"?date="+MON)["suspended"])
    free_slot=dict(first_guest,start=780,end=840)
    check("Приостановка блокирует гостя, клиента и администратора",status("POST",target+"/guest-bookings",free_slot)==403 and all(status("POST",target+"/bookings",dict(free_slot,admin=user==assigned),user)==403 for user in (client,assigned)))
    check("Перенос и отмена открыты при паузе",status("PATCH",target+"/bookings/"+old,dict(slot(750,810,rp),version=1),assigned)==200 and status("PATCH",target+"/bookings/"+old,dict(cancel,version=2),client)==200)
    check("Старая версия тарифа отклонена",status("PUT",path_rate,rates,platform)==409)
    check("Тариф сохранён",status("PUT",path_rate,dict(rates,version=2),platform)==200)
    row=summary()
    check("Отмена исключена из начисления",row["total"]==120550 and row["due"]==120000 and row["giftUsed"]==550 and row["bookings"]==1 and row["cancelled"]==1)
    check("Нулевой платёж отклонён",status("POST",path_pay,dict(pay,amount=0),platform)==400)
    post(path_pay,pay,platform)
    check("Частичная оплата и остаток",summary()["due"]==60000 and payments()[0]["note"]==pay["note"])
    check("Повтор платежа не увеличил сумму",status("POST",path_pay,pay,platform)==409 and summary()["paid"]==60000)
    post(path_pay,dict(pay,amount=60000,version=4),platform)
    check("Полная оплата подписки",summary()["due"]==0 and len(payments())==2)
    void_url=path_pay+"/"+payments()[0]["id"]+"/void"
    check("Аннулирование с сохранением истории",status("POST",void_url,dict(month=month,version=5),platform)==200 and summary()["due"]==60000 and bool(payments()[0]["voided"]))
    check("Возобновление записи",status("PUT",path_pause,dict(suspended=False,version=6),platform)==200 and status("POST",target+"/guest-bookings",free_slot)==200)
    next_month=(dt.date.fromisoformat(month+"-01")+dt.timedelta(days=32)).strftime("%Y-%m")
    check("Новый месяц наследует ставки без чужих платежей",summary(next_month)["total"]==120000 and summary(next_month)["paid"]==0)
    check("Ставки можно обнулить со следующего месяца",status("PUT",path_rate,dict(version=7,month=next_month,base=0,perRoom=0,perBooking=0),platform)==200 and summary(next_month)["total"]==0 and summary()["total"]==121100)
    group="Банковский перевод по QR"
    bank_path=prefix+"/bank-account"
    bill_path=target+"/subscription?month="+month
    bank=dict(recipient="ООО Тест",bank="Тестовый банк",account="40702810600000000001",inn="7701234560",kpp="770101001",bic="044525999",correspondent="30101810600000000999")
    def set_bank(v,data,user=platform):
        return status("PUT",bank_path,dict(version=v,bankAccount=data),user)
    check("Нет реквизитов по умолчанию", "transfer" not in get(bill_path,assigned))
    check("Только назначенный администратор читает расчёт",status("GET",bill_path)==401 and status("GET",bill_path,user=platform)==401 and all(status("GET",bill_path,user=x)==404 for x in [owner,client]))
    check("Бизнес не может подменить счёт",set_bank(8,bank,assigned)==401)
    for k,bad in [("account","40702810600000000002"),("bic","123"),("correspondent","30101810600000000998"),("inn","7701234561"),("kpp","abc"),("recipient","Тест|Sum=1")]:
        check("Отклонены неверные реквизиты "+k,set_bank(8,dict(bank,**{k:bad}))==400)
    check("Настройка счёта для одной студии",set_bank(8,bank)==200 and summary()["bankAccount"]==bank)
    check("Счёт скрыт от посетителей",bank["account"] not in json.dumps(get(target+"?date="+MON)))
    bill=get(bill_path,assigned)
    check("QR учитывает частичную оплату",bill["due"]==60000 and bill["transfer"]["payload"]==summary()["qr"] and "|Sum=60000|Purpose=" in summary()["qr"] and new_id in summary()["qr"] and month in summary()["qr"])
    check("Нет QR при нулевом балансе", "transfer" not in get(target+"/subscription?month="+next_month,assigned))
    check("Устаревшее изменение отклонено",set_bank(8,bank)==409)
    other=post(registry,dict(name="Другой получатель",phone=a),platform)["id"]
    other_bank=dict(bank,account="40702810900000000002",recipient="Вторая организация")
    other_prefix=registry+"/"+other
    check("Другая студия получает свой счёт",status("PUT",other_prefix+"/bank-account",dict(version=1,bankAccount=other_bank),platform)==200 and status("PUT",other_prefix+"/rates",dict(rates,version=2),platform)==200 and get("/businesses/"+other+"/subscription?month="+month,owner)["transfer"]["account"]==other_bank["account"] and get(bill_path,assigned)["transfer"]["account"]==bank["account"])
    post(path_pay,dict(pay,amount=bill["due"],version=9),platform)
    check("Полная оплата скрывает QR","transfer" not in get(bill_path,assigned) and "qr" not in summary())
    check("Отключение перевода для одной студии",status("PUT",other_prefix+"/bank-account",dict(version=3,remove=True),platform)==200 and "transfer" not in get("/businesses/"+other+"/subscription?month="+month,owner) and summary()["bankAccount"]==bank)
    group="Подневная подписка"
    current=get(registry,platform)["month"]
    daily_id=post(registry,dict(name="Подневная тарификация",phone=a),platform)["id"]
    daily_path=registry+"/"+daily_id
    daily_biz="/businesses/"+daily_id
    post(daily_biz+"/rooms",room,owner)
    def daily_row(m=current):
        return only(get(registry+"?month="+m,platform)["businesses"],daily_id)
    def bill_for(m=current):
        return get(daily_biz+"/subscription?month="+m,owner)
    def set_mode(mode,v,base,per_room,m=current):
        return status("PUT",daily_path+"/rates",dict(month=m,version=v,mode=mode,base=base,perRoom=per_room,perBooking=550),platform)
    def suspend(v,state):
        return status("PUT",daily_path+"/connection",dict(version=v,suspended=state),platform)
    check("Месячный тариф по умолчанию",daily_row()["rates"]["mode"]=="monthly" and summary()["rates"]["mode"]=="monthly")
    check("Неизвестный режим отклонён",set_mode("weekly",1,100,10)==400)
    check("Месячная сумма за зал",set_mode("monthly",1,100000,50000)==200 and daily_row()["total"]==150000)
    check("Смена на подневный тариф",set_mode("daily",2,1234,345)==200 and daily_row()["total"]==1579 and daily_row()["otherRates"]["base"]==100000)
    check("День подключения и добавления зала",bill_for()["activeDays"]==bill_for()["roomDays"]==1 and bill_for()["pausedDays"]==0 and bill_for()["total"]==1579)
    check("Будущие дни не начислены",bill_for(next_month)["total"]==0 and daily_row(next_month)["rates"]["mode"]=="daily")
    check("Пауза исключает плату за день и зал",suspend(3,True)==200 and bill_for()["pausedDays"]==1 and bill_for()["total"]==0)
    check("Возобновление в тот же день без удвоения",suspend(4,False)==200 and bill_for()["activeDays"]==1 and bill_for()["due"]==1579)
    post(daily_path+"/payments",dict(month=current,version=5,amount=1000),platform)
    check("Платёж сохраняется при возврате на месячный тариф",set_mode("monthly",6,100000,50000)==200 and bill_for()["due"]==149000 and daily_row()["otherRates"]["perRoom"]==345)
    check("Подневная ставка следующего месяца сохраняет прошлый период",set_mode("daily",7,1234,345,next_month)==200 and bill_for()["total"]==150000 and bill_for(next_month)["rates"]["mode"]=="daily" and daily_row(next_month)["otherRates"]["perRoom"]==50000)
    check("Подневный режим с разовой платой за брони",status("PUT",path_rate,dict(mode="daily",version=10,month=month,base=0,perRoom=0,perBooking=70000),platform)==200 and summary()["total"]==140000 and summary()["due"]==10000 and "|Sum=10000|" in summary()["qr"])
    check("Смена тарифа защищена от одновременного изменения",set_mode("daily",7,0,0)==409)
    group="Тариф по умолчанию"
    defaults="/platform/defaults"
    before=get(defaults,platform)
    check("Настройки доступны только платформе",all(status("GET",defaults,user=u)==401 and status("PUT",defaults,before,u)==401 for u in ("",owner,client)))
    check("Проверка сумм, режима и обязательных полей",all(status("PUT",defaults,v,platform)==400 for v in [dict(before,gift=-1),dict(before,perBooking=100000001),dict(before,dailyBase=0.25),dict(before,mode="weekly"),{k:v for k,v in before.items() if k!="gift"}]))
    new=dict(before,mode="daily",monthlyBase=200,monthlyPerRoom=300,dailyBase=456,dailyPerRoom=78,perBooking=1234,gift=4567)
    saved=api("PUT",defaults,new,platform)[0]
    try:
        check("Устаревшая версия отклонена",status("PUT",defaults,before,platform)==409 and get(defaults,platform)==saved)
        onboarded=post(registry,dict(name="Новый тариф",phone=a),platform)["id"]
        standalone=post("/businesses",dict(name="Самостоятельная регистрация"),owner)["id"]
        directory=get(registry,platform)["businesses"]
        for label,ident in [("Через платформу",onboarded),("Самостоятельно",standalone)]:
            row=only(directory,ident)
            check(label,row["rates"]==dict(mode="daily",base=456,perRoom=78,perBooking=1234) and row["otherRates"]==dict(mode="monthly",base=200,perRoom=300,perBooking=1234) and row["giftLeft"]==4567)
        check("Действующая студия сохраняет исходный тариф и подарок",only(directory,x)["rates"]==only(catalog["businesses"],x)["rates"] and only(directory,x)["gift"]==only(catalog["businesses"],x)["gift"])
        saved=api("PUT",defaults,dict(saved,gift=0,perBooking=0),platform)[0]
        zero=post("/businesses",dict(name="Без подарка"),owner)["id"]
        directory=get(registry,platform)["businesses"]
        check("Отключение подарка только для новых студий",only(directory,zero)["gift"]==0 and only(directory,zero)["rates"]["perBooking"]==0 and only(directory,standalone)["gift"]==4567)
    finally:
        api("PUT",defaults,dict(before,version=saved["version"]),platform)
    check("Выход платформы не завершает сессию бизнеса",status("POST","/platform/logout",{},both)==200 and status("GET",registry,user=platform)==401 and get("/me",both)["phone"]==a)
    group="Границы контракта"
    code=status("POST","/logout",None,stranger)
    check("Выход без тела и Content-Type по OpenAPI",code==200 and get("/me",stranger)["phone"]=="",f"HTTP {code}, сессия активна: {bool(get('/me',stranger)['phone'])}")
    check("Выход с JSON отзывает сессию",status("POST","/logout",{},owner)==200 and get("/me",owner)["phone"]=="" and status("GET","/mine",user=owner)==401)
    check("Прочие сессии не затронуты",get("/me",client)["phone"]==c)
    paths=set()
    for line in (ROOT/"api/openapi/openapi.yml").read_text().splitlines():
        if line.startswith("  /"):
            path=line.strip()[:-1]
        if re.fullmatch(r"    (get|post|patch|put|delete):",line):
            paths.add(line.strip()[:-1].upper()+" "+path)
    check("Все операции OpenAPI вызваны",paths==routes,f"{len(paths & routes)} / {len(paths)}")
    print("TOTAL",len(results),"FAIL",sum(not r["passed"] for r in results))


if __name__=="__main__":
    api_port=port()
    receiver=ThreadingHTTPServer(("127.0.0.1",0),Receiver)
    threading.Thread(target=receiver.serve_forever,daemon=True).start()
    with (OUT/"api-server.log").open("w") as log:
        try:
            main()
        finally:
            stop(app)
            stop(crm)
            receiver.shutdown()
            receiver.server_close()
            (OUT/"checks.json").write_text(json.dumps({"checks":results,"routes":sorted(routes)},ensure_ascii=False,indent=2))
    raise SystemExit(int(any(not r["passed"] for r in results)))
