def action(h,p,kind):
    h.send("winc/action",{"action":kind,"context":{"source":"toolbar","target":"editor","path":str(p),"remote":None}})
def choice(h,r,label):
    i=next(i for i,v in enumerate(r["params"]["items"]) if v["label"]==label)
    h.reply(r,{"index":i})
