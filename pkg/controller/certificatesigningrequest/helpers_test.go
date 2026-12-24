package certificatesigningrequest

import (
	"crypto/x509"
	"crypto/x509/pkix"
	"net"
	"net/url"
	"testing"

	capi "k8s.io/api/certificates/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestNodeServingCert(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(csr *capi.CertificateSigningRequest, x509cr *x509.CertificateRequest)
		want   bool
	}{
		{
			name:   "valid",
			mutate: func(*capi.CertificateSigningRequest, *x509.CertificateRequest) {},
			want:   true,
		},
		{
			name: "valid without key encipherment",
			mutate: func(csr *capi.CertificateSigningRequest, _ *x509.CertificateRequest) {
				csr.Spec.Usages = []capi.KeyUsage{capi.UsageDigitalSignature, capi.UsageServerAuth}
			},
			want: true,
		},
		{
			name: "org is not system:nodes",
			mutate: func(_ *capi.CertificateSigningRequest, x509cr *x509.CertificateRequest) {
				x509cr.Subject.Organization = []string{"foobar"}
			},
			want: false,
		},
		{
			name: "no DNS names or IPs",
			mutate: func(_ *capi.CertificateSigningRequest, x509cr *x509.CertificateRequest) {
				x509cr.DNSNames = nil
				x509cr.IPAddresses = nil
			},
			want: false,
		},
		{
			name: "only IPs",
			mutate: func(_ *capi.CertificateSigningRequest, x509cr *x509.CertificateRequest) {
				x509cr.DNSNames = nil
			},
			want: false,
		},
		{
			name: "only DNS names",
			mutate: func(_ *capi.CertificateSigningRequest, x509cr *x509.CertificateRequest) {
				x509cr.IPAddresses = nil
			},
			want: false,
		},
		{
			name: "email SAN",
			mutate: func(_ *capi.CertificateSigningRequest, x509cr *x509.CertificateRequest) {
				x509cr.EmailAddresses = []string{"node@example.com"}
			},
			want: false,
		},
		{
			name: "URI SAN",
			mutate: func(_ *capi.CertificateSigningRequest, x509cr *x509.CertificateRequest) {
				x509cr.URIs = []*url.URL{{Scheme: "spiffe", Host: "example.com"}}
			},
			want: false,
		},
		{
			name: "unknown usages",
			mutate: func(csr *capi.CertificateSigningRequest, _ *x509.CertificateRequest) {
				csr.Spec.Usages = []capi.KeyUsage{"foo", "bar"}
			},
			want: false,
		},
		{
			name: "extra client auth usage",
			mutate: func(csr *capi.CertificateSigningRequest, _ *x509.CertificateRequest) {
				csr.Spec.Usages = append(csr.Spec.Usages, capi.UsageClientAuth)
			},
			want: false,
		},
		{
			name: "CN does not start with system:node:",
			mutate: func(csr *capi.CertificateSigningRequest, x509cr *x509.CertificateRequest) {
				x509cr.Subject.CommonName = "system:foo:node-01"
				csr.Spec.Username = "system:foo:node-01"
			},
			want: false,
		},
		{
			name: "username does not match CN",
			mutate: func(csr *capi.CertificateSigningRequest, _ *x509.CertificateRequest) {
				csr.Spec.Username = "system:node:node-02"
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			csr := capi.CertificateSigningRequest{
				ObjectMeta: metav1.ObjectMeta{Name: "test-csr"},
				Spec: capi.CertificateSigningRequestSpec{
					Username: "system:node:node-01",
					Usages:   append([]capi.KeyUsage{}, kubeletServerUsages...),
				},
			}
			x509cr := x509.CertificateRequest{
				Subject: pkix.Name{
					Organization: []string{"system:nodes"},
					CommonName:   "system:node:node-01",
				},
				DNSNames:    []string{"node-01"},
				IPAddresses: []net.IP{net.ParseIP("10.0.0.1")},
			}
			tt.mutate(&csr, &x509cr)

			if got := isNodeServingCert(&csr, &x509cr); got != tt.want {
				t.Errorf("isNodeServingCert() = %v, want %v", got, tt.want)
			}
		})
	}
}
