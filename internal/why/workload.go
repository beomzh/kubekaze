package why

import "strings"

// CreateFailure explains why a controller cannot create its pods, from what
// the API server answered (a FailedCreate event or a ReplicaFailure condition).
func CreateFailure(msg string) Cause {
	m := strings.ToLower(msg)
	title, hint := "The controller cannot create pods",
		"The API server refused the pod; the message above says why."
	switch {
	case strings.Contains(m, "exceeded quota") || strings.Contains(m, "failed quota"):
		title = "A ResourceQuota refuses new pods"
		hint = "Free capacity or raise the quota (kubectl describe quota in this namespace). With \"failed quota\", set the requests and limits the quota asks for."
	case strings.Contains(m, "serviceaccount") && strings.Contains(m, "not found"):
		title = "The pod's ServiceAccount does not exist"
		hint = "Create the ServiceAccount, or fix serviceAccountName in the pod template."
	case strings.Contains(m, "webhook"):
		title = "An admission webhook rejects or cannot check the pods"
		hint = "Read the webhook's message. If it cannot be reached, check the service behind it (kubectl get validatingwebhookconfigurations,mutatingwebhookconfigurations)."
	case strings.Contains(m, "violates podsecurity") || strings.Contains(m, "security context constraint"):
		title = "The security policy rejects the pod template"
		hint = "Change the securityContext to what the namespace allows (Pod Security level, or an OpenShift SCC granted to the ServiceAccount)."
	case strings.Contains(m, "forbidden: maximum") || strings.Contains(m, "forbidden: minimum"):
		title = "A LimitRange refuses the pod's requests or limits"
		hint = "Adjust the requests and limits (kubectl describe limitrange in this namespace)."
	}
	return Cause{Title: title, Score: 90, Evidence: []string{oneLine(msg)}, Hint: hint}
}
