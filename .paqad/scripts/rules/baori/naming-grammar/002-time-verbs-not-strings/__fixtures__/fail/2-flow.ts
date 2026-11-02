export default class Complaint extends Agent {
  flow() {
    return this.wait("30 minutes").after('5m').step(SendReply)
  }
}
