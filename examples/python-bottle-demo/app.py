from bottle import Bottle, abort, run

from statlite_metrics import METRICS_PATH, StatLiteMetrics


app = Bottle()
metrics = StatLiteMetrics()


@app.get("/")
def index():
    return "Hello from Bottle"


@app.get("/bad-request")
def bad_request():
    abort(400)


@app.get("/error")
def error():
    abort(503)


@app.get(METRICS_PATH)
def statlite_metrics():
    return metrics.snapshot()


application = metrics.wrap(app)

if __name__ == "__main__":
    run(app=application, host="127.0.0.1", port=8080)
